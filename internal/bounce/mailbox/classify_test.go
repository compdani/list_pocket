package mailbox

import (
	"testing"

	"github.com/compdani/list_pocket/models"
)

func TestClassifyBounce(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{"5.1.1 unknown user is hard", "Status: 5.1.1\nDiagnostic-Code: smtp; 550 5.1.1 user unknown", models.BounceTypeHard},
		{"5.6.0 content error is soft", "Status: 5.6.0\nDiagnostic-Code: smtp; 554 5.6.0 message content rejected", models.BounceTypeSoft},
		{"5.6.1 media not supported is soft", "Status: 5.6.1", models.BounceTypeSoft},
		{"4.2.2 mailbox full is soft", "Status: 4.2.2", models.BounceTypeSoft},
		{"5.4.4 bad domain is hard", "Status: 5.4.4", models.BounceTypeHard},
		{"keyword fallback is hard", "The e-mail account does not exist", models.BounceTypeHard},
		{"nothing matched is soft", "something went wrong", models.BounceTypeSoft},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, _ := classifyBounce([]byte(tt.body)); got != tt.want {
				t.Errorf("classifyBounce(%q) = %s, want %s", tt.body, got, tt.want)
			}
		})
	}
}
