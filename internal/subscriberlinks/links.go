// Package subscriberlinks signs the parts of a public URL that authorize an action.
package subscriberlinks

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net/url"
	"strings"
	"time"

	pbcore "ganigeorgiev.com/pocketbase/pocketbase/core"
)

type Signer struct {
	key         []byte
	legacyUntil time.Time
	root        string
}

func Load(app pbcore.App, root string, strict bool) (*Signer, error) {
	var row struct {
		Secret   string `db:"secret"`
		Deadline int64  `db:"deadline"`
	}
	if err := app.DB().NewQuery("SELECT secret, deadline FROM subscriber_link_keys WHERE id=1").One(&row); err != nil {
		return nil, err
	}
	if strict {
		row.Deadline = 0
	}
	return &Signer{key: []byte(row.Secret), legacyUntil: time.Unix(row.Deadline, 0), root: strings.TrimRight(root, "/")}, nil
}

// Bind the route (including all record IDs), management mode and exact opt-in
// selection. Mail clients may append unrelated tracking parameters.
func (s *Signer) signature(path string, q url.Values) string {
	fields := url.Values{}
	for _, k := range []string{"manage", "l"} {
		fields[k] = q[k]
	}
	mac := hmac.New(sha256.New, s.key)
	mac.Write([]byte("v1\n" + path + "\n" + fields.Encode()))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (s *Signer) Sign(raw string) string {
	// Standalone manager users may supply their own URL templates without a signer.
	if s == nil {
		return raw
	}
	prefix := ""
	if s.root != "" && strings.HasPrefix(raw, s.root+"/") {
		prefix = s.root
	}
	path, query, _ := strings.Cut(strings.TrimPrefix(raw, prefix), "?")
	q, err := url.ParseQuery(query)
	if err != nil {
		return ""
	}
	q.Set("s", s.signature(path, q))
	return prefix + path + "?" + q.Encode()
}

func (s *Signer) Valid(u *url.URL, allowLegacy bool, now time.Time) bool {
	if s == nil {
		return false
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return false
	}
	sig, ok := q["s"]
	if !ok {
		return allowLegacy && now.Before(s.legacyUntil)
	}
	return len(sig) == 1 && hmac.Equal([]byte(sig[0]), []byte(s.signature(u.Path, q)))
}
