package models

import "testing"

// applyRegTplFuncs runs the shorthand-expansion regexes in order, the same
// way campaign and template compilation does.
func applyRegTplFuncs(s string) string {
	for _, r := range regTplFuncs {
		s = r.regExp.ReplaceAllString(s, r.replace)
	}
	return s
}

func TestTrackLinkShorthand(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "plain url",
			in:   `<a href="https://example.com/a?b=c@TrackLink">x</a>`,
			want: `<a href="{{ TrackLink "https://example.com/a?b=c" . }}">x</a>`,
		},
		{
			name: "percent-encoded url is not truncated",
			in:   `<a href="https://example.com/a%20b?q=%C3%A9@TrackLink">x</a>`,
			want: `<a href="{{ TrackLink "https://example.com/a%20b?q=%C3%A9" . }}">x</a>`,
		},
		{
			name: "unicode path",
			in:   `<a href="https://example.com/café/日本@TrackLink">x</a>`,
			want: `<a href="{{ TrackLink "https://example.com/café/日本" . }}">x</a>`,
		},
		{
			name: "combining marks",
			in:   `<a href="https://example.com/हिन्दी@TrackLink">x</a>`,
			want: `<a href="{{ TrackLink "https://example.com/हिन्दी" . }}">x</a>`,
		},
		{
			name: "stops at quote",
			in:   `<a href="https://example.com/a@TrackLink" class="b">x</a>`,
			want: `<a href="{{ TrackLink "https://example.com/a" . }}" class="b">x</a>`,
		},
		{
			name: "explicit call gets dot context",
			in:   `{{ TrackLink "https://example.com/a%20b" }}`,
			want: `{{ TrackLink "https://example.com/a%20b" . }}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := applyRegTplFuncs(tt.in); got != tt.want {
				t.Errorf("got  %s\nwant %s", got, tt.want)
			}
		})
	}
}
