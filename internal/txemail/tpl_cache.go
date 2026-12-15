package txemail

import (
	"crypto/sha256"
	"encoding/binary"
	"html/template"
	txttpl "text/template"

	"github.com/compdani/list_pocket/internal/lru"
	"github.com/compdani/list_pocket/models"
)

// Transactional templates used to be parsed from source on every send. The
// parse result is cached per (body, subject) and each send works on a Clone
// with that send's own function closures bound via Funcs, so per-message
// helpers (tracking UUIDs, subscriber aliases) are never shared. Masters in
// the cache are never executed, which keeps them cloneable.
var tplCache = lru.New[[sha256.Size]byte, cachedTpl](256)

type cachedTpl struct {
	body    *template.Template
	subject *txttpl.Template
}

func tplKey(body, subject string) [sha256.Size]byte {
	h := sha256.New()
	var n [8]byte
	binary.LittleEndian.PutUint64(n[:], uint64(len(body)))
	h.Write(n[:])
	h.Write([]byte(body))
	h.Write([]byte(subject))
	var k [sha256.Size]byte
	copy(k[:], h.Sum(nil))
	return k
}

// compileTpl is t.Compile(f) backed by tplCache.
func compileTpl(t *models.Template, f template.FuncMap) error {
	key := tplKey(t.Body, t.Subject)
	master, ok := tplCache.Get(key)
	if !ok {
		var probe models.Template
		probe.Body, probe.Subject = t.Body, t.Subject
		if err := probe.Compile(f); err != nil {
			return err
		}
		master = cachedTpl{body: probe.Tpl, subject: probe.SubjectTpl}
		tplCache.Add(key, master)
	}
	body, err := master.body.Clone()
	if err != nil {
		return err
	}
	t.Tpl = body.Funcs(f)
	t.SubjectTpl = nil
	if master.subject != nil {
		subj, err := master.subject.Clone()
		if err != nil {
			return err
		}
		t.SubjectTpl = subj.Funcs(txttpl.FuncMap(f))
	}
	return nil
}
