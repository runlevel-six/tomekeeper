package store

import (
	"context"
	"fmt"
	"slices"
)

// The named choices for how an article is set. Names rather than font stacks, widths
// and line heights, for the reason text sizes are: see textscale.go. What each is
// worth is written down only in tome.css.
const (
	// ArticleFontLiterata is the shipped face. The other two are whatever the
	// device has, and download nothing.
	ArticleFontLiterata = "literata"
	ArticleFontSerif    = "serif"
	ArticleFontSans     = "sans"

	LineWidthNarrower = "narrower"
	LineWidthNormal   = "normal"
	LineWidthWider    = "wider"

	LineSpacingTighter = "tighter"
	LineSpacingNormal  = "normal"
	LineSpacingLooser  = "looser"
)

// ArticleStyle is one reader's choice of all three.
type ArticleStyle struct {
	Font    string
	Width   string
	Spacing string
}

// DefaultArticleStyle is what an account has until it chooses something else.
func DefaultArticleStyle() ArticleStyle {
	return ArticleStyle{Font: ArticleFontLiterata, Width: LineWidthNormal, Spacing: LineSpacingNormal}
}

// ArticleFonts are the typefaces a reader may choose, in the order the settings page
// offers them.
func ArticleFonts() []string {
	return []string{ArticleFontLiterata, ArticleFontSerif, ArticleFontSans}
}

// LineWidths are the steps for the article column, narrowest first.
func LineWidths() []string {
	return []string{LineWidthNarrower, LineWidthNormal, LineWidthWider}
}

// LineSpacings are the steps for the space between lines, closest first.
func LineSpacings() []string {
	return []string{LineSpacingTighter, LineSpacingNormal, LineSpacingLooser}
}

// ArticleStyleValue normalizes whatever arrived in a form, each choice on its own.
// Anything missing or unrecognized becomes the default rather than an error, for the
// reason TextScaleValue gives.
func ArticleStyleValue(v ArticleStyle) ArticleStyle {
	style := DefaultArticleStyle()
	if slices.Contains(ArticleFonts(), v.Font) {
		style.Font = v.Font
	}
	if slices.Contains(LineWidths(), v.Width) {
		style.Width = v.Width
	}
	if slices.Contains(LineSpacings(), v.Spacing) {
		style.Spacing = v.Spacing
	}
	return style
}

// SetArticleStyle stores how one reader wants articles set.
func (s *Store) SetArticleStyle(ctx context.Context, userID UserID, style ArticleStyle) error {
	style = ArticleStyleValue(style)
	if _, err := s.pool.Exec(ctx,
		`UPDATE users SET article_font = $2, line_width = $3, line_spacing = $4 WHERE id = $1`,
		userID, style.Font, style.Width, style.Spacing); err != nil {
		return fmt.Errorf("storing the article style for user %d: %w", userID, err)
	}
	return nil
}
