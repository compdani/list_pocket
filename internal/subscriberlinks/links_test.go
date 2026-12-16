package subscriberlinks

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestSignatureScope(t *testing.T) {
	now := time.Now()
	s := Signer{key: []byte("test"), root: "https://example.com/base", legacyUntil: now.Add(time.Hour)}
	raw := "/o/sub?l=first&l=second"
	signed := strings.TrimPrefix(s.Sign(s.root+raw), s.root)
	check := func(path string, legacy bool, at time.Time, want bool) {
		t.Helper()
		u, err := url.Parse(path)
		if err != nil || s.Valid(u, legacy, at) != want {
			t.Fatalf("unexpected verification for %s: %v", path, err)
		}
	}
	check(signed, false, now, true)
	check(signed+"&utm_source=news", false, now, true)
	check(raw, true, now, true)
	check(raw, true, s.legacyUntil, false)
	check(raw, false, now, false)
	for _, path := range []string{raw + "&s=", signed + "&s=duplicate", signed + "&l=extra", strings.Replace(signed, "first", "third", 1), strings.Replace(signed, "/o/", "/subscription/wipe/", 1), strings.Replace(signed, "sub", "other", 1), signed + "&manage=true"} {
		check(path, true, now, false)
	}
}
