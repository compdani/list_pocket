package main

import (
	"crypto/sha256"
	"encoding/binary"
	"sync"

	"github.com/compdani/list_pocket/internal/lru"
	"github.com/compdani/list_pocket/models"
)

// Public archive pages (/archive/{id}, /archive.xml, /archive/latest) and the
// per-subscriber "view in browser" page (/m/{camp}/{sub}) used to re-parse the
// campaign's Go templates (and re-run Markdown) on every hit. Compiled
// templates are immutable once built and safe for concurrent Execute, so they
// are cached here keyed by a hash of every input the compiler reads; any edit
// to the campaign or its template therefore produces a new key, and nothing
// can be served stale. The cache lives on App, so a settings reload (new
// manager and template funcs) starts empty.
const campaignTplCacheSize = 256

type compiledCampaignTpl struct {
	camp models.Campaign // only the *Tpl fields are used
}

type campaignTplCache struct {
	once  sync.Once
	cache *lru.Cache[[sha256.Size]byte, compiledCampaignTpl]
}

func campaignTplKey(c *models.Campaign, subjectOnly bool) [sha256.Size]byte {
	h := sha256.New()
	write := func(s string) {
		var n [8]byte
		binary.LittleEndian.PutUint64(n[:], uint64(len(s)))
		h.Write(n[:])
		h.Write([]byte(s))
	}
	kind := "full"
	if subjectOnly {
		kind = "subject"
	}
	altValid := "0"
	if c.AltBody.Valid {
		altValid = "1"
	}
	for _, s := range []string{kind, c.RecordID, c.Messenger, c.ContentType, c.TemplateType, c.Subject, c.TemplateBody, c.Body, altValid, c.AltBody.String} {
		write(s)
	}
	var key [sha256.Size]byte
	copy(key[:], h.Sum(nil))
	return key
}

// compileCampaignCached is camp.CompileTemplate (or CompileSubjectTemplate)
// with compiled templates reused across requests.
func (a *App) compileCampaignCached(camp *models.Campaign, subjectOnly bool) error {
	cc := &a.campTpls
	cc.once.Do(func() { cc.cache = lru.New[[sha256.Size]byte, compiledCampaignTpl](campaignTplCacheSize) })

	key := campaignTplKey(camp, subjectOnly)
	if hit, ok := cc.cache.Get(key); ok {
		camp.Tpl, camp.TextTpl, camp.SubjectTpl, camp.AltBodyTpl = hit.camp.Tpl, hit.camp.TextTpl, hit.camp.SubjectTpl, hit.camp.AltBodyTpl
		return nil
	}

	compile := camp.CompileTemplate
	if subjectOnly {
		compile = camp.CompileSubjectTemplate
	}
	if err := compile(a.manager.TemplateFuncs(camp)); err != nil {
		return err
	}
	var entry compiledCampaignTpl
	entry.camp.Tpl, entry.camp.TextTpl, entry.camp.SubjectTpl, entry.camp.AltBodyTpl = camp.Tpl, camp.TextTpl, camp.SubjectTpl, camp.AltBodyTpl
	cc.cache.Add(key, entry)
	return nil
}
