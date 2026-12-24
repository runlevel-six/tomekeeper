package store

import "testing"

// Each choice is normalized on its own: one bad value must not cost the other two.
func TestArticleStyleValue(t *testing.T) {
	d := DefaultArticleStyle()

	tests := []struct {
		name     string
		in, want ArticleStyle
	}{
		{"nothing sent", ArticleStyle{}, d},
		{"known values", ArticleStyle{"sans", "wider", "looser"}, ArticleStyle{"sans", "wider", "looser"}},
		{"unknown font", ArticleStyle{"inter", "narrower", "tighter"}, ArticleStyle{d.Font, "narrower", "tighter"}},
		{"unknown width", ArticleStyle{"serif", "looser", "tighter"}, ArticleStyle{"serif", d.Width, "tighter"}},
		{"unknown spacing", ArticleStyle{"serif", "wider", "wider"}, ArticleStyle{"serif", "wider", d.Spacing}},
		{"case matters", ArticleStyle{"Sans", "Wider", "Looser"}, d},
	}
	for _, tt := range tests {
		if got := ArticleStyleValue(tt.in); got != tt.want {
			t.Errorf("%s: ArticleStyleValue(%+v) = %+v, want %+v", tt.name, tt.in, got, tt.want)
		}
	}
}
