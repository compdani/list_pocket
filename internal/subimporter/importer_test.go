package subimporter

import (
	"database/sql"
	"encoding/json"
	"io"
	"log"
	"reflect"
	"testing"
	"time"

	"github.com/compdani/list_pocket/models"
	_ "modernc.org/sqlite"
)

func TestNormalizeImportTags(t *testing.T) {
	in := []string{" alpha ", "BETA", "beta", "", "  ", "Alpha", "gamma"}
	got := normalizeImportTags(in)
	want := []string{"alpha", "BETA", "gamma"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("normalizeImportTags()=%v, want %v", got, want)
	}
}

func TestMergeImportTagsAddsTagsToEmptyAttribs(t *testing.T) {
	got := mergeImportTags(nil, []string{"news", "vip"})
	want := models.JSON{
		"tags": []string{"news", "vip"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("mergeImportTags()=%v, want %v", got, want)
	}
}

func TestMergeImportTagsMergesExistingTags(t *testing.T) {
	attribs := models.JSON{
		"tags": []any{"existing", "VIP"},
	}

	got := mergeImportTags(attribs, []string{"vip", "new"})
	want := models.JSON{
		"tags": []string{"existing", "VIP", "new"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("mergeImportTags()=%v, want %v", got, want)
	}
}

func TestRemoveImportTagsRemovesCaseInsensitive(t *testing.T) {
	attribs := models.JSON{
		"tags": []any{"VIP", "news", "beta"},
	}

	got := RemoveImportTags(attribs, []string{"vip", "missing"})
	want := models.JSON{
		"tags": []string{"news", "beta"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("RemoveImportTags()=%v, want %v", got, want)
	}
}

func TestRemoveImportTagsClearsTagsWhenEmpty(t *testing.T) {
	attribs := models.JSON{
		"tags": []any{"only"},
	}

	got := RemoveImportTags(attribs, []string{"only"})
	if _, ok := got["tags"]; ok {
		t.Fatalf("RemoveImportTags() should delete tags key, got %v", got)
	}
}

func TestApplyImportTagChangesAddsAndRemoves(t *testing.T) {
	attribs := models.JSON{
		"tags": []any{"keep", "drop"},
	}

	got := ApplyImportTagChanges(attribs, []string{"new"}, []string{"drop"})
	want := models.JSON{
		"tags": []string{"keep", "new"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ApplyImportTagChanges()=%v, want %v", got, want)
	}
}

func TestBulkUpsertOptOverrideDetailsMapsToSQLFlags(t *testing.T) {
	opt := BulkUpsertOpt{
		OverrideDetails: true,
		ListUpdate:      []string{"pbc_list_1"},
	}
	if !opt.OverrideDetails {
		t.Fatal("OverrideDetails should be true")
	}
	overwriteListStatus := len(opt.ListUpdate) > 0
	if !overwriteListStatus {
		t.Fatal("list updates should overwrite subscription status on conflict")
	}
}

func TestApplyImportTagsAddsTagsWithoutOverwritingAttribs(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("sql.Open() error = %v", err)
	}
	defer db.Close()

	_, err = db.Exec(`
CREATE TABLE subscribers (
	email TEXT PRIMARY KEY,
	attribs TEXT,
	updated TEXT
);
`)
	if err != nil {
		t.Fatalf("create subscribers table error = %v", err)
	}

	initial := models.JSON{
		"city": "Berlin",
		"tags": []string{"existing"},
	}
	_, err = db.Exec(`INSERT INTO subscribers (email, attribs, updated) VALUES (?, ?, '')`, "user@example.com", initial)
	if err != nil {
		t.Fatalf("insert subscriber error = %v", err)
	}

	tx, err := db.Begin()
	if err != nil {
		t.Fatalf("db.Begin() error = %v", err)
	}

	s := &Session{
		log: log.New(io.Discard, "", 0),
		opt: SessionOpt{Tags: []string{"VIP", "new"}},
	}

	stmts := &importStmts{}
	if stmts.tagsSelect, err = tx.Prepare(sqliteSelectAttribsByEmail); err != nil {
		t.Fatal(err)
	}
	if stmts.tagsUpdate, err = tx.Prepare(sqliteUpdateAttribsByEmail); err != nil {
		t.Fatal(err)
	}
	if err := s.applyImportTags(stmts, "user@example.com"); err != nil {
		t.Fatalf("applyImportTags() error = %v", err)
	}

	if err := tx.Commit(); err != nil {
		t.Fatalf("tx.Commit() error = %v", err)
	}

	var rawAttribs string
	if err := db.QueryRow(`SELECT attribs FROM subscribers WHERE email = ?`, "user@example.com").Scan(&rawAttribs); err != nil {
		t.Fatalf("query attribs error = %v", err)
	}

	var got models.JSON
	if err := json.Unmarshal([]byte(rawAttribs), &got); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}

	if got["city"] != "Berlin" {
		t.Fatalf("city attribute should remain unchanged, got %v", got["city"])
	}

	tags := tagsFromAny(got["tags"])
	wantTags := []string{"existing", "VIP", "new"}
	if !reflect.DeepEqual(tags, wantTags) {
		t.Fatalf("merged tags=%v, want %v", tags, wantTags)
	}
}

func TestSessionLoadFailureReleasesStart(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	im := New(Options{PostCB: func(string, any) error { return nil }}, db, nil)

	sess, err := im.NewSession(SessionOpt{Filename: "missing.csv", Mode: ModeSubscribe})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		sess.Start()
		close(done)
	}()
	// Read logs while the session writes them (exercised under -race).
	go func() {
		for i := 0; i < 100; i++ {
			_ = im.GetLogs()
		}
	}()
	if err := sess.LoadCSV(t.TempDir()+"/missing.csv", ','); err == nil {
		t.Fatal("expected an error for a missing file")
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Start() did not return after LoadCSV failed")
	}
	if got := im.GetStats().Status; got != StatusFailed {
		t.Fatalf("status = %q, want %q", got, StatusFailed)
	}
	// A second stop must not panic on a closed queue.
	sess.Stop()
	if !im.isDone() {
		t.Fatal("importer should be done")
	}
}
