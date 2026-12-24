package server

import (
	"net/http"

	"github.com/runlevel-six/tomekeeper/internal/store"
)

// settingsPage is the reader's own preferences.
type settingsPage struct {
	pageData

	Palettes []store.Theme
	Modes    []struct{ Value, Name string }

	Palette string
	Mode    string
	Saved   bool

	// TextSizes are the named steps, and TextSize is the stored one.
	TextSizes []struct{ Value, Name, Blurb string }
	TextSize  string

	// ArticleChoices are the article's typeface, column width and line spacing, each
	// with the stored value marked. The sample beside them needs nothing from here: the
	// attributes on the document element style it, as they do an article.
	ArticleChoices []articleChoice

	// MarkOnScroll is the stored preference, which is what the checkbox shows.
	MarkOnScroll bool

	// Retain is the stored retention window as the picker's value, and
	// RetentionChoices are the options.
	Retain           string
	RetentionChoices []store.RetentionChoice

	// PollEvery is the stored general cadence as the picker's value, PollChoices
	// are the options, and PollFloor names the shortest this instance will honor.
	PollEvery   string
	PollChoices []store.PollChoice
	PollFloor   string

	// Problem is a reason a save did not happen, in the reader's terms.
	Problem string

	// Export describes the download offered here, or is nil when the archive could
	// not be counted.
	Export *exportSummary

	// ConfirmLeave asks before deleting the reader's own account. Two steps like
	// every other irreversible control here, and the only one that ends with the
	// reader having no account to come back to.
	ConfirmLeave bool

	// ConfirmSignOut asks before ending every session.
	//
	// A two-step confirmation rather than a button that acts, like the bulk mark
	// and unsubscribe: the content security policy has no unsafe-inline, so there
	// is no JavaScript dialog available, and this is an action whose effect is
	// mostly on devices the reader is not looking at.
	ConfirmSignOut bool

	// SSO is the single sign-on section, nil when it is not configured.
	SSO *ssoStatus
}

// articleChoice is one of the three choices about how articles are set.
type articleChoice struct {
	// Field is what the form calls it, and Legend what the reader is shown.
	Field, Legend string
	Stored        string
	Steps         []struct{ Value, Name, Blurb string }
}

// articleChoices describes the three as the settings page offers them, with a word
// about each step for the reason the text sizes have one.
func articleChoices(d pageData) []articleChoice {
	type steps = []struct{ Value, Name, Blurb string }
	return []articleChoice{
		{"article_font", "Article font", d.ArticleFont, steps{
			{store.ArticleFontLiterata, "Literata", "Made for reading on a screen, and what this has always used"},
			{store.ArticleFontSerif, "Device serif", "The one your device already has"},
			{store.ArticleFontSans, "Device sans", "The one your device already has"},
		}},
		{"line_width", "Line width", d.LineWidth, steps{
			{store.LineWidthNarrower, "Narrower", "Fewer words to a line"},
			{store.LineWidthNormal, "Normal", "What this has always been"},
			{store.LineWidthWider, "Wider", "More words to a line, where the screen has room"},
		}},
		{"line_spacing", "Line spacing", d.LineSpacing, steps{
			{store.LineSpacingTighter, "Tighter", "More lines on screen at once"},
			{store.LineSpacingNormal, "Normal", "What this has always been"},
			{store.LineSpacingLooser, "Looser", "Easier to find the next line"},
		}},
	}
}

// handleSaveRetention stores how long this reader keeps what they have read.
//
// Its own route rather than a field on the settings form, and the reason is written
// on that form already: it posts every preference it holds, so an absent checkbox
// means off. A second form posting to the same place would be a partial submission
// that silently turned the others off — which is precisely what the comment there
// warns a future preference must not do.
func (s *Server) handleSaveRetention(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "that form could not be read", http.StatusBadRequest)
		return
	}

	// Matched against the offered windows rather than parsed freely, so a
	// hand-crafted POST cannot ask for one nobody offered. That matters more here
	// than for a palette: this setting deletes things.
	window, ok := store.RetentionFor(r.PostFormValue("retain"))
	if !ok {
		s.renderSettings(w, r, http.StatusBadRequest, false,
			"That is not one of the retention windows, so nothing was saved.")
		return
	}

	if err := s.store.System().SetRetention(r.Context(), signedInUser(r), window); err != nil {
		s.log.Error("saving the retention window failed", "error", err)
		s.renderSettings(w, r, http.StatusInternalServerError, false,
			"That could not be saved. The log will say why.")
		return
	}

	s.log.Info("stored a retention window", "user_id", signedInUser(r), "window", window)
	s.renderSettings(w, r, http.StatusOK, true, "")
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	s.renderSettings(w, r, http.StatusOK, false, "")
}

// handleSignOutEverywhere revokes every session this reader has, including the one
// making the request.
//
// Bumping the epoch is what does it; clearing the cookie afterwards is a courtesy
// so this browser goes straight to the sign-in page instead of presenting a
// credential that will now be refused.
func (s *Server) handleSignOutEverywhere(w http.ResponseWriter, r *http.Request) {
	userID := signedInUser(r)

	if _, err := s.store.System().BumpSessionEpoch(r.Context(), userID); err != nil {
		s.log.Error("signing out everywhere failed", "user_id", userID, "error", err)
		s.renderSettings(w, r, http.StatusInternalServerError, false,
			"Those sessions could not be ended. The log will say why, and nothing changed.")
		return
	}

	s.log.Info("signed out everywhere", "user_id", userID)
	s.sessions.Clear(w)
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

// handleSaveSettings stores a changed preference.
//
// Renders rather than redirects, like the other forms here, so the confirmation
// belongs to the request that earned it. Re-posting is harmless: setting a theme
// to what it already is changes nothing.
func (s *Server) handleSaveSettings(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "that form could not be read", http.StatusBadRequest)
		return
	}

	userID := signedInUser(r)

	// Read before anything is written, so a cadence that means nothing costs the
	// save rather than leaving the palette stored and the interval not.
	interval, ok := store.PollIntervalFor(r.PostFormValue("poll_every"))
	if !ok {
		s.renderSettings(w, r, http.StatusBadRequest, false,
			"That is not a checking interval, so nothing was saved.")
		return
	}

	// Assembled from the known lists rather than taken from the form, so a
	// hand-crafted POST cannot put an arbitrary string into an HTML attribute.
	theme := store.ThemeValue(r.PostFormValue("palette"), r.PostFormValue("mode"))

	if err := s.store.SetTheme(r.Context(), userID, theme); err != nil {
		s.log.Error("saving the theme failed", "error", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	// Normalized against the known steps for the same reason: this value is written
	// into a data attribute on the document element, and the stylesheet can only
	// map the names it knows.
	if err := s.store.SetTextScale(r.Context(), userID,
		store.TextScaleValue(r.PostFormValue("text_size"))); err != nil {
		s.log.Error("saving the text size failed", "error", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	// Missing or unknown values become the defaults, as the text size does.
	if err := s.store.SetArticleStyle(r.Context(), userID, store.ArticleStyleValue(store.ArticleStyle{
		Font:    r.PostFormValue("article_font"),
		Width:   r.PostFormValue("line_width"),
		Spacing: r.PostFormValue("line_spacing"),
	})); err != nil {
		s.log.Error("saving the article style failed", "error", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	// The count is logged rather than shown. "How often" is the question the reader
	// asked; how many feeds that moved forward is the worker's business, and it is
	// the number worth having when somebody asks why a poll happened when it did.
	moved, err := s.store.SetDefaultPollInterval(r.Context(), userID, interval)
	if err != nil {
		s.log.Error("saving the default poll interval failed", "error", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	s.log.Info("stored the default poll interval",
		"poll_every", store.PollChoiceValue(interval), "brought_forward", moved)

	// An absent checkbox means off — which is only safe because this form always
	// posts every preference it holds. A partial POST would silently turn things off,
	// so a future preference that arrives from somewhere else needs its own route
	// rather than a second reading of this one.
	if err := s.store.SetMarkReadOnScroll(r.Context(), userID,
		r.PostFormValue("mark_on_scroll") == "on"); err != nil {
		s.log.Error("saving the mark-on-scroll preference failed", "error", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	s.renderSettings(w, r, http.StatusOK, true, "")
}

func (s *Server) renderSettings(w http.ResponseWriter, r *http.Request, status int,
	saved bool, problem string,
) {
	page := settingsPage{
		pageData:  s.pageData(r, "settings"),
		Palettes:  store.Palettes,
		Modes:     store.Modes,
		Saved:     saved,
		Problem:   problem,
		Export:    s.exportSummaryFor(r),
		PollFloor: s.pollFloorLabel(),

		ConfirmSignOut: r.URL.Query().Get("signout") == "all",
		ConfirmLeave:   r.URL.Query().Get("leave") == "yes",
		SSO:            s.ssoStatusFor(r),
	}
	page.Palette, page.Mode = store.SplitTheme(page.Theme)

	// Named steps with a word about each, because "Larger" alone does not say
	// larger than what. The blurbs are the only thing that makes the difference
	// between two adjacent steps legible before choosing one.
	page.TextSizes = []struct{ Value, Name, Blurb string }{
		{store.TextScaleSmaller, "Smaller", "More on screen at once"},
		{store.TextScaleNormal, "Normal", "What this has always been"},
		{store.TextScaleLarger, "Larger", "Easier at arm's length"},
		{store.TextScaleLargest, "Largest", "Largest this goes"},
	}
	page.TextSize = page.TextScale
	page.ArticleChoices = articleChoices(page.pageData)
	// Read back from pageData rather than from the form that may have just set it, so
	// the checkbox reports what is stored — a save that failed silently would
	// otherwise show as a save that worked. The cadence picker is read back for the
	// same reason.
	page.MarkOnScroll = page.MarkReadOnScroll
	page.RetentionChoices = store.RetentionChoices
	page.Retain = store.RetentionValue(page.RetainAfterRead)
	page.PollEvery = store.PollChoiceValue(page.DefaultPollInterval)
	page.PollChoices = s.pollChoices(page.PollEvery)

	s.render(w, status, "settings", page)
}
