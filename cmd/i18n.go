package main

import (
	"encoding/json"
	"fmt"
	iofs "io/fs"
	"regexp"
	"sort"

	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/compdani/list_pocket/internal/apperr"
	"github.com/compdani/list_pocket/internal/assets"
	"github.com/compdani/list_pocket/internal/i18n"
)

type i18nLang struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

type i18nLangRaw struct {
	Code string `json:"_.code"`
	Name string `json:"_.name"`
}

var reLangCode = regexp.MustCompile(`[^a-zA-Z_0-9\\-]`)

// GetI18nLang returns the JSON language pack given the language code.
func (a *App) GetI18nLang(re *pbcore.RequestEvent) error {
	lang := pathParam(re, "lang")
	if len(lang) > 6 || reLangCode.MatchString(lang) {
		return apperr.BadRequest("Invalid language code.")
	}

	pack, ok := a.langs.pack(lang, a.fs)
	if !ok {
		return apperr.BadRequest("Unknown language.")
	}

	return writeCachedBlob(re, "application/json", pack.etag, pack.body)
}

// getI18nLangList returns the list of available i18n languages.
func getI18nLangList(fsys iofs.FS) ([]i18nLang, error) {
	list, err := assets.Glob(fsys, "/i18n/*.json")
	if err != nil {
		return nil, err
	}

	var out []i18nLang
	for _, l := range list {
		b, err := assets.ReadFile(fsys, l)
		if err != nil {
			return out, fmt.Errorf("error reading lang file: %s: %v", l, err)
		}

		var r i18nLangRaw
		if err := json.Unmarshal(b, &r); err != nil {
			return out, fmt.Errorf("error parsing lang file: %s: %v", l, err)
		}

		out = append(out, i18nLang(r))
	}

	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Code < out[j].Code
	})

	return out, nil
}

// The bool indicates whether the specified language could be loaded. If it couldn't
// be, the app shouldn't halt but throw a warning.
func getI18nLang(lang string, fsys iofs.FS) (*i18n.I18n, bool, error) {
	const def = "en"

	b, err := assets.ReadFile(fsys, fmt.Sprintf("/i18n/%s.json", def))
	if err != nil {
		return nil, false, fmt.Errorf("error reading default i18n language file: %s: %v", def, err)
	}

	i, err := i18n.New(b)
	if err != nil {
		return nil, false, fmt.Errorf("error unmarshalling i18n language: %s: %v", lang, err)
	}

	// The default pack is already loaded; don't read and merge it twice.
	if lang == def {
		return i, true, nil
	}

	b, err = assets.ReadFile(fsys, fmt.Sprintf("/i18n/%s.json", lang))
	if err != nil {
		return i, true, fmt.Errorf("error reading i18n language file: %s: %v", lang, err)
	}
	if err := i.Load(b); err != nil {
		return i, true, fmt.Errorf("error loading i18n language file: %s: %v", lang, err)
	}

	return i, true, nil
}
