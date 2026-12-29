package server

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"chat.php.spb/internal/domain"
	"chat.php.spb/internal/settings"
)

// applyUserSettingsForm reads the shared appearance/preferences fields used by
// both the self-service profile and the admin usersetup page. Rights checks are
// applied by the caller with SanitizeUserSettings.
func applyUserSettingsForm(r *http.Request, us *domain.UserSettings, cfg *settings.Settings) {
	_ = r.ParseForm()
	if theme := strings.TrimSpace(r.PostFormValue("theme")); listHas(domain.AllowedThemes, theme) {
		us.Theme = theme
	}
	us.NickStyle = parseStyleForm(r, "nick", us.NickStyle)
	us.TextStyle = parseStyleForm(r, "text", us.TextStyle)
	us.HighlightOwn = r.PostFormValue("highlight_own") != ""
	us.HighlightMention = r.PostFormValue("highlight_mention") != ""
	us.IgnoreNicks = r.PostFormValue("ignore_nicks") != ""
	us.IgnoreTexts = r.PostFormValue("ignore_texts") != ""
	us.IgnoreFonts = r.PostFormValue("ignore_fonts") != ""
	us.Invisible = r.PostFormValue("invisible") != ""
	us.EventsEnabled = r.PostFormValue("events_enabled") != ""
	if n, err := parseIntForm(r.PostFormValue("transliterate_mode")); err == nil && n >= 0 && n <= 2 {
		us.TransliterateMode = n
	}
	if n, err := parseIntForm(r.PostFormValue("time_show")); err == nil && n >= -1 && n <= 2 {
		us.TimeShow = n
	}
	if values, present := r.PostForm["status_index"]; present {
		if n, err := parseIntForm(values[0]); err == nil && n >= 0 && n < len(cfg.Statuses) {
			us.StatusIndex = n
		}
	}
	us.InfoMessage = strings.TrimSpace(r.PostFormValue("info_message"))
	if utf8.RuneCountInString(us.InfoMessage) > 200 {
		us.InfoMessage = string([]rune(us.InfoMessage)[:200])
	}
	us.MyStatus = strings.TrimSpace(r.PostFormValue("my_status"))
	if utf8.RuneCountInString(us.MyStatus) > 200 {
		us.MyStatus = string([]rune(us.MyStatus)[:200])
	}
	if r.PostFormValue("my_status") == "" {
		us.MyStatus = ""
	}
	us.Theme = domain.NormalizeTheme(us.Theme, cfg.DefaultTheme)
}
