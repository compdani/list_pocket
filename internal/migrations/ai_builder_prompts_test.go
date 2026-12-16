package migrations

import (
	"strings"
	"testing"
)

func TestAIBuilderDefaultPromptsCoverEveryEditorMode(t *testing.T) {
	prompts := aiBuilderDefaultPrompts()
	modes := []string{"richtext", "html", "markdown", "plain", "visual", "grapes_mjml"}
	if len(prompts) != len(modes) {
		t.Fatalf("got %d prompts, want %d", len(prompts), len(modes))
	}
	for _, mode := range modes {
		p := prompts[mode]
		for _, want := range []string{"contentType must be " + mode + ".", "@TrackLink", "UnsubscribeURL", "Subscriber.FirstName"} {
			if !strings.Contains(p, want) {
				t.Errorf("%s prompt is missing %q", mode, want)
			}
		}
	}
}
