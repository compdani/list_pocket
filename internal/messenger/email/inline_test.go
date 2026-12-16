package email

import (
	"strings"
	"testing"

	"github.com/compdani/list_pocket/models"
	"net/textproto"
)

func TestInlineMIME(t *testing.T) {
	image := models.Attachment{Inline: true, Name: "a.png", Content: []byte("image"), Header: textproto.MIMEHeader{"Content-Type": {"image/png"}, "Content-Transfer-Encoding": {"base64"}}}
	image.Header.Set("Content-ID", "<a@listpocket>")
	image.Header.Set("Content-Disposition", "inline")
	msg := models.Message{From: "test@example.org", To: []string{"other@example.org"}, Subject: "Test", Body: []byte(`<img src="cid:a@listpocket">`), Attachments: []models.Attachment{image}}
	for _, mixed := range []bool{false, true} {
		if mixed {
			msg.AltBody = []byte("text")
			msg.Attachments = append(msg.Attachments, models.Attachment{Name: "a.txt", Header: textproto.MIMEHeader{"Content-Type": {"text/plain"}, "Content-Disposition": {"attachment"}, "Content-Transfer-Encoding": {"base64"}}, Content: []byte("hello")})
		}
		em := buildEmail(&Server{}, msg)
		raw, err := em.Bytes()
		if err != nil {
			t.Fatal(err)
		}
		wire := strings.ToLower(string(raw))
		for _, want := range []string{"multipart/related", "content-id: <a@listpocket>", "content-disposition: inline", "cid:a@listpocket", "aw1hz2u="} {
			if !strings.Contains(wire, want) {
				t.Fatalf("missing %s: %s", want, wire)
			}
		}
		if strings.Contains(wire, "multipart/mixed") != mixed || strings.Contains(wire, "multipart/alternative") != mixed {
			t.Fatal(wire)
		}
	}
}
