package manager

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"net/url"
	"strings"
	"sync"

	"github.com/compdani/list_pocket/models"
	"golang.org/x/net/html"
)

const inlineBudget = 1 << 20

// InlineImages belongs to one campaign run or one batch of test messages.
// Both successful and failed lookups are bounded, including personalized URLs.
type InlineImages struct {
	mu    sync.Mutex
	used  int
	parts map[string]models.Attachment
}

func (cache *InlineImages) lookup(store Store, src string) models.Attachment {
	u, err := url.Parse(src)
	if err != nil || u.User != nil || !strings.HasPrefix(u.Path, "/") || (u.Scheme != "" && u.Scheme != "http" && u.Scheme != "https") {
		return models.Attachment{}
	}
	// The provider fetches by stored filename, never via a recipient-supplied URL.
	u.RawQuery, u.Fragment, u.ForceQuery = "", "", false
	key := u.String()
	if len(key) > 2048 {
		return models.Attachment{}
	}
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if cache.parts == nil {
		cache.parts = make(map[string]models.Attachment)
	}
	if part, ok := cache.parts[key]; ok {
		return part
	}
	if cache.used >= inlineBudget || len(cache.parts) >= 256 {
		return models.Attachment{}
	}
	part, err := store.GetInlineImage(key, inlineBudget-cache.used)
	if err != nil || len(part.Content) == 0 || len(part.Content) > inlineBudget-cache.used {
		cache.parts[key] = models.Attachment{}
		return models.Attachment{}
	}
	cache.used += len(part.Content)
	cid := fmt.Sprintf("%x@listpocket", sha256.Sum256(part.Content))
	part.Header.Set("Content-ID", "<"+cid+">")
	part.Header.Set("Content-Disposition", "inline")
	part.Inline = true
	cache.parts[key] = part
	return part
}

// EmbedImages runs only on the delivery path. Archive, preview and web
// rendering continue to use the original campaign and provider URLs.
func (m *Manager) EmbedImages(msg *CampaignMessage, cache *InlineImages) {
	c := msg.Campaign
	if c.Attribs["embed_images"] != true || c.ContentType == models.CampaignContentTypePlain || (c.Messenger != "email" && !strings.HasPrefix(c.Messenger, "email-")) || m.store == nil {
		return
	}
	z := html.NewTokenizer(bytes.NewReader(msg.body))
	var out bytes.Buffer
	offset, last := 0, 0
	seen := make(map[string]bool)
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			break
		}
		start := offset
		offset += len(z.Raw())
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
			continue
		}
		// Only materialize image tokens. Copy all other markup byte-for-byte.
		raw := z.Raw()
		if len(raw) < 5 || !bytes.EqualFold(raw[1:4], []byte("img")) {
			continue
		}
		tok := z.Token()
		if tok.Data != "img" {
			continue
		}
		for i, attr := range tok.Attr {
			if attr.Key != "src" {
				continue
			}
			part := cache.lookup(m.store, attr.Val)
			if !part.Inline {
				break
			}
			id := models.ContentID(part.Header.Get("Content-ID"))
			if !seen[id] {
				msg.inline = append(msg.inline, part)
				seen[id] = true
			}
			tok.Attr[i].Val = "cid:" + id
			out.Write(msg.body[last:start])
			out.WriteString(tok.String())
			last = offset
			break
		}
	}
	if last != 0 {
		out.Write(msg.body[last:])
		msg.body = out.Bytes()
	}
}
