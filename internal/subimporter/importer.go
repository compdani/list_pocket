// Package subimporter implements a bulk ZIP/CSV importer of subscribers.
// It implements a simple queue for buffering imports and committing records
// to DB along with ZIP and CSV handling utilities. It is meant to be used as
// a singleton as each Importer instance is stateful, where it keeps track of
// an import in progress. Only one import should happen on a single importer
// instance at a time.
package subimporter

import (
	"archive/zip"
	"bytes"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/mail"
	"os"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/compdani/list_pocket/internal/i18n"
	"github.com/compdani/list_pocket/internal/utils"
	"github.com/compdani/list_pocket/models"
	"github.com/gofrs/uuid/v5"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

const (
	// commitBatchSize is the number of inserts to commit in a single SQL transaction.
	commitBatchSize = 10000
)

const (
	sqliteUpsertSubscriber = `
INSERT INTO subscribers (uuid, email, phone, first_name, last_name, name, attribs, status, created, updated)
VALUES (?, ?, ?, ?, ?, ?, ?, 'enabled', (strftime('%Y-%m-%d %H:%M:%fZ')), (strftime('%Y-%m-%d %H:%M:%fZ')))
ON CONFLICT(email) DO UPDATE SET
	phone=(CASE WHEN ? THEN excluded.phone ELSE subscribers.phone END),
	first_name=(CASE WHEN ? THEN excluded.first_name ELSE subscribers.first_name END),
	last_name=(CASE WHEN ? THEN excluded.last_name ELSE subscribers.last_name END),
	name=(CASE WHEN ? THEN excluded.name ELSE subscribers.name END),
	attribs=(CASE WHEN ? THEN excluded.attribs ELSE subscribers.attribs END),
	updated=(strftime('%Y-%m-%d %H:%M:%fZ'));
`

	sqliteUpsertSubscriberLists = `
INSERT INTO subscriber_lists (subscriber_id, list_id, status, sms_status, updated)
SELECT
	s.id,
	j.value,
	CASE WHEN s.status = 'blocklisted' THEN 'unsubscribed' ELSE ? END,
	CASE WHEN s.status = 'blocklisted' THEN 'unsubscribed' ELSE ? END,
	(strftime('%Y-%m-%d %H:%M:%fZ'))
FROM subscribers s
JOIN json_each(?) AS j
WHERE s.email = ?
ON CONFLICT (subscriber_id, list_id) DO UPDATE SET
	updated = (strftime('%Y-%m-%d %H:%M:%fZ')),
	status = CASE WHEN ? THEN excluded.status ELSE subscriber_lists.status END,
	sms_status = CASE WHEN ? THEN excluded.sms_status ELSE subscriber_lists.sms_status END;
`

	sqliteUpsertBlocklistedSubscriber = `
INSERT INTO subscribers (uuid, email, phone, first_name, last_name, name, attribs, status, created, updated)
VALUES (?, ?, ?, ?, ?, ?, ?, 'blocklisted', (strftime('%Y-%m-%d %H:%M:%fZ')), (strftime('%Y-%m-%d %H:%M:%fZ')))
ON CONFLICT (email) DO UPDATE SET
	status='blocklisted',
	updated=(strftime('%Y-%m-%d %H:%M:%fZ'));
`

	sqliteSelectAttribsByEmail = `SELECT attribs FROM subscribers WHERE email = ?`

	sqliteUpdateAttribsByEmail = `
UPDATE subscribers
SET attribs = ?, updated = (strftime('%Y-%m-%d %H:%M:%fZ'))
WHERE email = ?;
`

	sqliteMarkSubscriptionsUnsubscribed = `
UPDATE subscriber_lists
SET status='unsubscribed', updated=(strftime('%Y-%m-%d %H:%M:%fZ'))
WHERE subscriber_id = (SELECT id FROM subscribers WHERE email = ?);
`
)

// Various import statuses.
const (
	StatusNone      = "none"
	StatusImporting = "importing"
	StatusStopping  = "stopping"
	StatusFinished  = "finished"
	StatusFailed    = "failed"

	ModeSubscribe = "subscribe"
	ModeBlocklist = "blocklist"
)

// Importer represents the bulk CSV subscriber import system.
type Importer struct {
	opt  Options
	db   *sql.DB
	i18n *i18n.I18n

	domainBlocklist       map[string]struct{}
	hasBlocklistWildcards bool
	hasBlocklist          bool

	domainAllowlist       map[string]struct{}
	hasAllowlistWildcards bool
	hasAllowlist          bool

	stop   chan bool
	status Status
	sync.RWMutex
}

// Options represents import options.
type Options struct {
	UpsertStmt         *sql.Stmt
	BlocklistStmt      *sql.Stmt
	UpdateListDateStmt *sql.Stmt
	ResolveListIDs     func([]int) ([]string, error)
	PostCB             func(subject string, data any) error

	DomainBlocklist []string
	DomainAllowlist []string
}

// Session represents a single import session.
type Session struct {
	im       *Importer
	subQueue chan SubReq
	log      *log.Logger

	// closeOnce guards subQueue so every exit path (stop, EOF, error) can
	// close it and Start() always returns. failed is set by a loader that gave
	// up so Start() discards the open batch instead of reporting success.
	closeOnce sync.Once
	failed    atomic.Bool

	opt SessionOpt
}

// logBuffer is a mutex-guarded log sink: the session goroutines write to it
// while HTTP handlers read it through GetLogs().
type logBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

// maxLogBytes bounds the retained import log; older output is dropped.
const maxLogBytes = 1 << 20

func (l *logBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.buf.Len()+len(p) > maxLogBytes {
		// Keep the newest half of the buffer.
		keep := l.buf.Bytes()[l.buf.Len()-min(l.buf.Len(), maxLogBytes/2):]
		tail := append([]byte(nil), keep...)
		l.buf.Reset()
		l.buf.Write(tail)
	}
	return l.buf.Write(p)
}

// Bytes returns a copy of the buffered log.
func (l *logBuffer) Bytes() []byte {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]byte(nil), l.buf.Bytes()...)
}

// SessionOpt represents the options for an importer session.
type SessionOpt struct {
	Filename           string   `json:"filename"`
	Mode               string   `json:"mode"`
	SubStatus          string   `json:"subscription_status"`
	Overwrite          bool     `json:"overwrite"`
	OverwriteUserInfo  bool     `json:"overwrite_userinfo"`
	OverwriteSubStatus bool     `json:"overwrite_subscription_status"`
	Delim              string   `json:"delim"`
	Tags               []string `json:"tags"`
	ListIDs            []int    `json:"lists"`
	ListRecordIDs      []string `json:"list_record_ids"`
}

// Status represents statistics from an ongoing import session.
type Status struct {
	Name     string `json:"name"`
	Total    int    `json:"total"`
	Imported int    `json:"imported"`
	Status   string `json:"status"`
	logBuf   *logBuffer
}

// SubReq is a wrapper over the Subscriber model.
type SubReq struct {
	models.Subscriber
	Lists          []int    `json:"lists"`
	ListRecordIDs  []string `json:"list_record_ids"`
	ListUUIDs      []string `json:"list_uuids"`
	PreconfirmSubs bool     `json:"preconfirm_subscriptions"`
}

type importStatusTpl struct {
	Name     string
	Status   string
	Imported int
	Total    int
}

var (
	// ErrIsImporting is thrown when an import request is made while an
	// import is already running.
	ErrIsImporting = errors.New("import is already running")

	csvHeaders = map[string]bool{
		"email":      true,
		"phone":      true,
		"name":       true,
		"first_name": true,
		"last_name":  true,
		"attributes": true}

	regexCleanStr = regexp.MustCompile("[[:^ascii:]]")
)

// New returns a new instance of Importer.
func New(opt Options, db *sql.DB, i *i18n.I18n) *Importer {
	im := Importer{
		opt:             opt,
		db:              db,
		i18n:            i,
		domainBlocklist: make(map[string]struct{}, len(opt.DomainBlocklist)),
		domainAllowlist: make(map[string]struct{}, len(opt.DomainAllowlist)),
		status:          Status{Status: StatusNone, logBuf: &logBuffer{}},
		stop:            make(chan bool, 1),
	}

	// Domain blocklist.
	mp, hasWildcards := makeDomainMap(opt.DomainBlocklist)
	im.domainBlocklist = mp
	im.hasBlocklistWildcards = hasWildcards
	im.hasBlocklist = len(mp) > 0

	// Domain allowlist.
	mp, hasWildcards = makeDomainMap(opt.DomainAllowlist)
	im.domainAllowlist = mp
	im.hasAllowlistWildcards = hasWildcards
	im.hasAllowlist = len(mp) > 0

	return &im
}

// NewSession returns an new instance of Session. It takes the name
// of the uploaded file, but doesn't do anything with it but retains it for stats.
func (im *Importer) NewSession(opt SessionOpt) (*Session, error) {
	if !im.isDone() {
		return nil, errors.New("an import is already running")
	}

	// For API backwards compatibility, if the old 'overwrite'
	// field is set, set both overwrite fields to true.
	if opt.Overwrite {
		opt.OverwriteUserInfo = true
		opt.OverwriteSubStatus = true
	}
	opt.Tags = normalizeImportTags(opt.Tags)

	logBuf := &logBuffer{}
	im.Lock()
	im.status = Status{Status: StatusImporting,
		Name:   opt.Filename,
		logBuf: logBuf}
	im.Unlock()

	s := &Session{
		im:       im,
		log:      log.New(logBuf, "", log.Ldate|log.Ltime|log.Lmicroseconds|log.Lshortfile),
		subQueue: make(chan SubReq, commitBatchSize),
		opt:      opt,
	}

	s.log.Printf("processing '%s'", opt.Filename)
	return s, nil
}

// GetStats returns the global Stats of the importer.
func (im *Importer) GetStats() Status {
	im.RLock()
	defer im.RUnlock()

	return Status{
		Name:     im.status.Name,
		Status:   im.status.Status,
		Total:    im.status.Total,
		Imported: im.status.Imported,
	}
}

// GetLogs returns the log entries of the last import session.
func (im *Importer) GetLogs() []byte {
	im.RLock()
	buf := im.status.logBuf
	im.RUnlock()

	if buf == nil {
		return []byte{}
	}

	return buf.Bytes()
}

// setStatus sets the Importer's status.
func (im *Importer) setStatus(status string) {
	im.Lock()
	im.status.Status = status
	im.Unlock()
}

// getStatus get's the Importer's status.
func (im *Importer) getStatus() string {
	im.RLock()
	status := im.status.Status
	im.RUnlock()
	return status
}

// isDone returns true if the importer is working (importing|stopping).
func (im *Importer) isDone() bool {
	// Read the field directly: calling getStatus() here would take a second,
	// recursive RLock, which deadlocks if a writer is waiting in between.
	im.RLock()
	st := im.status.Status
	im.RUnlock()

	return st != StatusImporting && st != StatusStopping
}

// incrementImportCount sets the Importer's "imported" counter.
func (im *Importer) incrementImportCount(n int) {
	im.Lock()
	im.status.Imported += n
	im.Unlock()
}

// sendNotif sends admin notifications for import completions.
func (im *Importer) sendNotif(status string) error {
	var (
		s   = im.GetStats()
		out = importStatusTpl{
			Name:     s.Name,
			Status:   status,
			Imported: s.Imported,
			Total:    s.Total,
		}
		subject = fmt.Sprintf("%s: %s import", cases.Title(language.Und).String(status), s.Name)
	)
	return im.opt.PostCB(subject, out)
}

// Start is a blocking function that selects on a channel queue until all
// subscriber entries in the import session are imported. It should be
// invoked as a goroutine.
func (s *Session) Start() {
	var (
		tx    *sql.Tx
		err   error
		total = 0
		cur   = 0
	)

	listIDs := make([]int, len(s.opt.ListIDs))
	copy(listIDs, s.opt.ListIDs)

	listRecordIDs := append([]string(nil), s.opt.ListRecordIDs...)
	if len(listRecordIDs) == 0 && s.im.opt.ResolveListIDs != nil {
		listRecordIDs, err = s.im.opt.ResolveListIDs(listIDs)
		if err != nil {
			s.im.setStatus(StatusFailed)
			s.log.Printf("error resolving list IDs: %v", err)
			s.im.sendNotif(StatusFailed)
			return
		}
	}

	b, err := json.Marshal(listRecordIDs)
	if err != nil {
		s.im.setStatus(StatusFailed)
		s.log.Printf("error marshaling list IDs: %v", err)
		s.im.sendNotif(StatusFailed)
		return
	}
	listIDsJSON := string(b)
	listIDsArg := any(listIDsJSON)
	s.log.Printf("import session config: mode=%q sub_status=%q list_ids=%v list_record_ids=%v tags=%v list_ids_json=%s overwrite_userinfo=%v overwrite_subscription_status=%v",
		s.opt.Mode, s.opt.SubStatus, listIDs, listRecordIDs, s.opt.Tags, listIDsJSON, s.opt.OverwriteUserInfo, s.opt.OverwriteSubStatus)

	var stmts *importStmts
	for sub := range s.subQueue {
		if cur == 0 {
			// New transaction batch.
			tx, err = s.im.db.Begin()
			if err != nil {
				s.log.Printf("error creating DB transaction: %v", err)
				continue
			}
			// Statements prepared on the tx are closed by Commit/Rollback.
			if stmts, err = prepareImportStmts(tx, s.opt.Mode, len(s.opt.Tags) > 0); err != nil {
				s.log.Printf("error preparing import statements: %v", err)
				tx.Rollback()
				break
			}
		}

		uu, err := uuid.NewV4()
		if err != nil {
			s.log.Printf("error generating UUID: %v", err)
			tx.Rollback()
			break
		}

		if s.opt.Mode == ModeSubscribe {
			if _, err = stmts.upsert.Exec(uu, sub.Email, sub.Phone, sub.FirstName, sub.LastName, sub.Name, sub.Attribs, s.opt.OverwriteUserInfo, s.opt.OverwriteUserInfo, s.opt.OverwriteUserInfo, s.opt.OverwriteUserInfo, s.opt.OverwriteUserInfo); err == nil {
				if err = s.applyImportTags(stmts, sub.Email); err != nil {
					s.log.Printf("error merging import tags: %v", err)
				}
			}
			if err == nil {
				_, err = stmts.lists.Exec(s.opt.SubStatus, s.opt.SubStatus, listIDsJSON, sub.Email, s.opt.OverwriteSubStatus, s.opt.OverwriteSubStatus)
			}
		} else if s.opt.Mode == ModeBlocklist {
			if _, err = stmts.block.Exec(uu, sub.Email, sub.Phone, sub.FirstName, sub.LastName, sub.Name, sub.Attribs); err == nil {
				_, err = stmts.unsub.Exec(sub.Email)
			}
		}
		if err != nil {
			s.log.Printf("error executing insert: %v", err)
			tx.Rollback()
			break
		}
		cur++
		total++

		// Batch size is met. Commit.
		if cur%commitBatchSize == 0 {
			if err := tx.Commit(); err != nil {
				tx.Rollback()
				s.log.Printf("error committing to DB: %v", err)
			} else {
				s.im.incrementImportCount(cur)
				s.log.Printf("imported %d", total)
			}

			cur = 0
		}
	}

	// A loader gave up (bad file, ZIP error): drop the open batch and keep the
	// failed status instead of reporting a finished import.
	if s.failed.Load() {
		if cur > 0 && tx != nil {
			tx.Rollback()
		}
		s.im.setStatus(StatusFailed)
		s.log.Printf("import failed")
		return
	}

	// Queue's closed and there's nothing left to commit.
	if cur == 0 {
		s.im.setStatus(StatusFinished)
		s.log.Printf("imported finished")
		if _, err := s.im.opt.UpdateListDateStmt.Exec(listIDsArg); err != nil {
			s.log.Printf("error updating lists date: %v", err)
		}
		s.im.sendNotif(StatusFinished)
		return
	}

	// Queue's closed and there are records left to commit.
	if err := tx.Commit(); err != nil {
		tx.Rollback()
		s.im.setStatus(StatusFailed)
		s.log.Printf("error committing to DB: %v", err)
		s.im.sendNotif(StatusFailed)
		return
	}

	s.im.incrementImportCount(cur)
	s.im.setStatus(StatusFinished)
	s.log.Printf("imported finished")
	if _, err := s.im.opt.UpdateListDateStmt.Exec(listIDsArg); err != nil {
		s.log.Printf("error updating lists date: %v", err)
	}

	s.im.sendNotif(StatusFinished)
}

// Stop stops an active import session. It is safe to call more than once.
func (s *Session) Stop() {
	s.closeOnce.Do(func() { close(s.subQueue) })
}

// Fail marks the session as failed and closes its queue so Start() returns.
func (s *Session) Fail() {
	s.failed.Store(true)
	s.im.setStatus(StatusFailed)
	s.Stop()
}

// importStmts are the statements one import transaction runs per row.
type importStmts struct {
	upsert, lists, block, unsub *sql.Stmt
	tagsSelect, tagsUpdate      *sql.Stmt
}

func prepareImportStmts(tx *sql.Tx, mode string, withTags bool) (*importStmts, error) {
	var (
		st  importStmts
		err error
	)
	prep := func(dst **sql.Stmt, q string) {
		if err == nil {
			*dst, err = tx.Prepare(q)
		}
	}
	switch mode {
	case ModeSubscribe:
		prep(&st.upsert, sqliteUpsertSubscriber)
		prep(&st.lists, sqliteUpsertSubscriberLists)
		if withTags {
			prep(&st.tagsSelect, sqliteSelectAttribsByEmail)
			prep(&st.tagsUpdate, sqliteUpdateAttribsByEmail)
		}
	case ModeBlocklist:
		prep(&st.block, sqliteUpsertBlocklistedSubscriber)
		prep(&st.unsub, sqliteMarkSubscriptionsUnsubscribed)
	}
	return &st, err
}

// ExtractZIP takes a ZIP file's path and extracts all .csv files in it to
// a temporary directory, and returns the name of the temp directory and the
// list of extracted .csv files.
func (s *Session) ExtractZIP(srcPath string, maxCSVs int) (string, []string, error) {
	if s.im.isDone() {
		return "", nil, ErrIsImporting
	}

	failed := true
	defer func() {
		if failed {
			s.im.setStatus(StatusFailed)
		}
	}()

	z, err := zip.OpenReader(srcPath)
	if err != nil {
		return "", nil, err
	}
	defer z.Close()

	// Create a temporary directory to extract the files.
	dir, err := os.MkdirTemp("", "listpocket")
	if err != nil {
		s.log.Printf("error creating temporary directory for extracting ZIP: %v", err)
		return "", nil, err
	}
	defer func() {
		if failed {
			_ = os.RemoveAll(dir)
		}
	}()

	files := make([]string, 0, len(z.File))
	for _, f := range z.File {
		fName := f.FileInfo().Name()

		// Skip directories.
		if f.FileInfo().IsDir() {
			s.log.Printf("skipping directory '%s'", fName)
			continue
		}

		// Skip files without the .csv extension.
		if !strings.HasSuffix(strings.ToLower(fName), ".csv") {
			s.log.Printf("skipping non .csv file '%s'", fName)
			continue
		}

		s.log.Printf("extracting '%s'", fName)
		if err := s.extractZIPFile(f, dir, fName); err != nil {
			return "", nil, err
		}
		s.log.Printf("extracted '%s'", fName)

		files = append(files, fName)
		if len(files) > maxCSVs {
			s.log.Printf("won't extract any more files. Maximum is %d", maxCSVs)
			break
		}
	}

	if len(files) == 0 {
		s.log.Println("no CSV files found in the ZIP")
		return "", nil, errors.New("no CSV files found in the ZIP")
	}

	failed = false
	return dir, files, nil
}

// extractZIPFile copies one ZIP entry to dir, closing both handles before the
// next entry is processed.
func (s *Session) extractZIPFile(f *zip.File, dir, fName string) error {
	src, err := f.Open()
	if err != nil {
		s.log.Printf("error opening '%s' from ZIP: '%v'", fName, err)
		return err
	}
	defer src.Close()

	out, err := os.OpenFile(dir+"/"+fName, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, f.Mode())
	if err != nil {
		s.log.Printf("error creating '%s/%s': '%v'", dir, fName, err)
		return err
	}
	if _, err := io.Copy(out, src); err != nil {
		out.Close()
		s.log.Printf("error extracting to '%s/%s': '%v'", dir, fName, err)
		return err
	}
	return out.Close()
}

// LoadCSV loads a CSV file and validates and imports the subscriber entries in it.
func (s *Session) LoadCSV(srcPath string, delim rune) error {
	if s.im.isDone() {
		// Still release Start(), which is ranging over the queue.
		s.failed.Store(true)
		s.Stop()
		return ErrIsImporting
	}

	// Default status is "failed" in case the function
	// returns at one of the many possible errors.
	// Every return closes the queue so Start() never blocks forever.
	failed := true
	defer func() {
		if failed {
			s.Fail()
			return
		}
		s.Stop()
	}()

	f, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer f.Close()

	// Count the total number of lines in the file. This doesn't distinguish
	// between "blank" and non "blank" lines, and is only used to derive
	// the progress percentage for the frontend.
	numLines, err := countLines(f)
	if err != nil {
		s.log.Printf("error counting lines in '%s': '%v'", srcPath, err)
		return err
	}

	if numLines == 0 {
		return errors.New("empty file")
	}

	// Exclude the header from count.
	s.im.Lock()
	s.im.status.Total = numLines - 1
	s.im.Unlock()

	// Rewind, now that we've done a linecount on the same handler.
	_, _ = f.Seek(0, 0)
	rd := csv.NewReader(f)
	rd.Comma = delim
	// Row values are copied into the map below, so the record slice can be reused.
	rd.ReuseRecord = true

	// Read the header.
	csvHdr, err := rd.Read()
	if err != nil {
		s.log.Printf("error reading header from '%s': '%v'", srcPath, err)
		return err
	}

	hdrKeys := s.mapCSVHeaders(csvHdr, csvHeaders)
	// email is a required header.
	if _, ok := hdrKeys["email"]; !ok {
		s.log.Printf("'email' column not found in '%s'", srcPath)
		return errors.New("'email' column not found")
	}

	var (
		lnHdr = len(hdrKeys)
		i     = 0
	)
	for {
		i++

		// Check for the stop signal.
		select {
		case <-s.im.stop:
			failed = false
			s.log.Println("stop request received")
			return nil
		default:
		}

		cols, err := rd.Read()
		if err == io.EOF {
			break
		} else if err != nil {
			if err, ok := err.(*csv.ParseError); ok && err.Err == csv.ErrFieldCount {
				s.log.Printf("skipping line %d. %v", i, err)
				continue
			} else {
				s.log.Printf("error reading CSV '%s'", err)
				return err
			}
		}

		lnCols := len(cols)
		if lnCols < lnHdr {
			s.log.Printf("skipping line %d. column count (%d) does not match minimum header count (%d)", i, lnCols, lnHdr)
			continue
		}

		// Iterate the key map and based on the indices mapped earlier,
		// form a map of key: csv_value, eg: email: user@user.com.
		row := make(map[string]string, lnCols)
		for key := range hdrKeys {
			row[key] = cols[hdrKeys[key]]
		}

		sub := SubReq{}
		sub.Email = row["email"]
		sub.Phone = row["phone"]

		sub.Name = row["name"]
		sub.FirstName = row["first_name"]
		sub.LastName = row["last_name"]

		sub, err = s.im.ValidateFields(sub)
		if err != nil {
			s.log.Printf("skipping line %d: %v: %v", i, err, cols)
			continue
		}

		// JSON attributes.
		if len(row["attributes"]) > 0 {
			var (
				attribs models.JSON
				b       = []byte(row["attributes"])
			)
			if err := json.Unmarshal(b, &attribs); err != nil {
				s.log.Printf("skipping invalid attributes JSON on line %d for '%s': %v", i, sub.Email, err)
			} else {
				sub.Attribs = attribs
			}
		}
		sub.Attribs = mergeImportTags(sub.Attribs, s.opt.Tags)

		// Send the subscriber to the queue.
		s.subQueue <- sub
	}

	failed = false

	return nil
}

// Stop sends a signal to stop the existing import.
func (im *Importer) Stop() {
	if im.getStatus() != StatusImporting {
		im.Lock()
		im.status = Status{Status: StatusNone}
		im.Unlock()

		return
	}

	select {
	case im.stop <- true:
		im.setStatus(StatusStopping)
	default:
	}
}

// SanitizeEmail validates and sanitizes an e-mail string and returns the lowercased,
// e-mail component of an e-mail string.
func (im *Importer) SanitizeEmail(email string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))

	// Since `mail.ParseAddress` parses an email address which can also contain optional name component
	// here we check if incoming email string is same as the parsed email.Address. So this eliminates
	// any valid email address with name and also valid address with empty name like `<abc@example.com>`.
	em, err := mail.ParseAddress(email)
	if err != nil || em.Address != email || models.IsPlaceholderEmail(em.Address) {
		return "", errors.New(im.i18n.T("subscribers.invalidEmail"))
	}

	// Check if the e-mail's domain is blocklisted. The e-mail domain and blocklist config
	// are always lowercase.
	if im.hasAllowlist || im.hasBlocklist {
		d := strings.Split(em.Address, "@")
		if len(d) != 2 {
			return em.Address, nil
		}

		domain := d[1]

		// If there's an allowlist, check if the domain is in it. Checking blocklist after that is moot.
		if im.hasAllowlist {
			if !im.checkInList(domain, im.hasAllowlistWildcards, im.domainAllowlist) {
				return "", errors.New(im.i18n.T("subscribers.domainBlocklisted"))
			}
		} else if im.hasBlocklist {
			if im.checkInList(domain, im.hasBlocklistWildcards, im.domainBlocklist) {
				return "", errors.New(im.i18n.T("subscribers.domainBlocklisted"))
			}
		}
	}

	return em.Address, nil
}

// ValidateFields validates incoming subscriber field values and returns sanitized fields.
func (im *Importer) ValidateFields(s SubReq) (SubReq, error) {
	if len(s.Email) > 1000 {
		return s, errors.New(im.i18n.T("subscribers.invalidEmail"))
	}

	em, err := im.SanitizeEmail(s.Email)
	if err != nil {
		return s, err
	}
	s.Email = strings.ToLower(em)
	s.Phone = utils.NormalizePhone(s.Phone)
	if len(s.Phone) > 64 {
		return s, errors.New(im.i18n.T("globals.messages.invalidData"))
	}

	s.NormalizeName()
	if len(s.Name) == 0 {
		name := strings.ToLower(strings.Split(s.Email, "@")[0])

		parts := strings.Fields(strings.ReplaceAll(name, ".", " "))
		for n, p := range parts {
			parts[n] = cases.Title(language.Und).String(p)
		}

		s.FirstName, s.LastName = models.SplitSubscriberName(strings.Join(parts, " "))
		s.NormalizeName()
	}

	return s, nil
}

func normalizeImportTags(tags []string) []string {
	seen := make(map[string]struct{}, len(tags))
	out := make([]string, 0, len(tags))
	for _, tag := range tags {
		tag = strings.TrimSpace(tag)
		if tag == "" {
			continue
		}
		key := strings.ToLower(tag)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, tag)
	}
	return out
}

func tagsFromAny(v any) []string {
	switch vv := v.(type) {
	case []string:
		return append([]string{}, vv...)
	case []any:
		out := make([]string, 0, len(vv))
		for _, item := range vv {
			switch val := item.(type) {
			case string:
				out = append(out, val)
			case []byte:
				out = append(out, string(val))
			}
		}
		return out
	default:
		return nil
	}
}

func mergeImportTags(attribs models.JSON, tags []string) models.JSON {
	if len(tags) == 0 {
		return attribs
	}
	if attribs == nil {
		attribs = models.JSON{}
	}

	merged := append(tagsFromAny(attribs["tags"]), tags...)
	normalized := normalizeImportTags(merged)
	if len(normalized) > 0 {
		attribs["tags"] = normalized
	}
	return attribs
}

func (s *Session) applyImportTags(stmts *importStmts, email string) error {
	if len(s.opt.Tags) == 0 || stmts.tagsSelect == nil {
		return nil
	}

	var rawAttribs sql.NullString
	if err := stmts.tagsSelect.QueryRow(email).Scan(&rawAttribs); err != nil {
		return err
	}

	var attribs models.JSON
	if rawAttribs.Valid && strings.TrimSpace(rawAttribs.String) != "" {
		if err := json.Unmarshal([]byte(rawAttribs.String), &attribs); err != nil {
			s.log.Printf("invalid subscriber attribs JSON while importing tags for %q: %v", email, err)
			attribs = nil
		}
	}

	// Import tags are additive only: merge new tags into existing tags,
	// but never remove existing tags through importer operations.
	mergedAttribs := mergeImportTags(attribs, s.opt.Tags)
	_, err := stmts.tagsUpdate.Exec(mergedAttribs, email)

	return err
}

// Check the domain against the given map of domains (block/allowlist).
func (im *Importer) checkInList(domain string, hasWildcards bool, mp map[string]struct{}) bool {
	// Check the domain as-is.
	if _, ok := mp[domain]; ok {
		return true
	}

	// If there are wildcards in the list and the email domain has a subdomain, check that.
	if hasWildcards && strings.Count(domain, ".") > 1 {
		parts := strings.Split(domain, ".")

		// Replace the first part of the subdomain with * and check if that exists in the list.
		// Eg: test.mail.example.com => *.mail.example.com
		parts[0] = "*"
		domain = strings.Join(parts, ".")

		if _, ok := mp[domain]; ok {
			return true
		}
	}

	return false
}

// mapCSVHeaders takes a list of headers obtained from a CSV file, a map of known headers,
// and returns a new map with each of the headers in the known map mapped by the position (0-n)
// in the given CSV list.
func (s *Session) mapCSVHeaders(csvHdrs []string, knownHdrs map[string]bool) map[string]int {
	// Map 0-n column index to the header keys, name: 0, email: 1 etc.
	// This is to allow dynamic ordering of columns in th CSV.
	hdrKeys := make(map[string]int)
	for i, h := range csvHdrs {
		// Clean the string of non-ASCII characters (BOM etc.).
		h := regexCleanStr.ReplaceAllString(strings.TrimSpace(h), "")
		if _, ok := knownHdrs[h]; !ok {
			s.log.Printf("ignoring unknown header '%s'", h)
			continue
		}
		hdrKeys[h] = i
	}

	return hdrKeys
}

// countLines counts the number of line breaks in a file. This does not
// distinguish between "blank" and non "blank" lines.
// Credit: https://stackoverflow.com/a/24563853
func countLines(r io.Reader) (int, error) {
	var (
		buf      = make([]byte, 32*1024)
		count    = 0
		lineSep  = byte('\n')
		lastByte byte
	)

	for {
		c, err := r.Read(buf)
		if c > 0 {
			count += bytes.Count(buf[:c], []byte{lineSep})
			lastByte = buf[c-1]
		}

		if err == io.EOF {
			break
		}
		if err != nil {
			return count, err
		}
	}

	if lastByte != 0 && lastByte != lineSep {
		count++
	}

	return count, nil
}

func makeDomainMap(domains []string) (map[string]struct{}, bool) {
	var (
		out          = make(map[string]struct{}, len(domains))
		hasWildCards = false
	)
	for _, d := range domains {
		out[d] = struct{}{}

		// Domains with *. as the subdomain prefix, strip that
		// and add the full domain to the blocklist as well.
		// eg: *.example.com => example.com
		if strings.Contains(d, "*.") {
			hasWildCards = true
			out[strings.TrimPrefix(d, "*.")] = struct{}{}
		}
	}

	return out, hasWildCards
}
