package domain

import (
	"encoding/json"
	"strings"

	"chat.php.spb/internal/settings"
)

// Style describes the legacy nickcss / text-style fields in a safe structured
// form. Empty strings mean "use the theme default".
type Style struct {
	Font       string `json:"font,omitempty"`
	Bold       bool   `json:"bold,omitempty"`
	Size       int    `json:"size,omitempty"`
	Color      string `json:"color,omitempty"`
	Background string `json:"background,omitempty"`
}

type EventOverride struct {
	Notify          *bool `json:"notify,omitempty"`
	Sound           *bool `json:"sound,omitempty"`
	Save            *bool `json:"save,omitempty"`
	CooldownSeconds *int  `json:"cooldown_seconds,omitempty"`
}

// UserSettings is the per-user chat profile stored in users.settings_json (or
// in the session for guests).
type UserSettings struct {
	Theme             string                   `json:"theme,omitempty"`
	NickStyle         Style                    `json:"nick_style,omitempty"`
	TextStyle         Style                    `json:"text_style,omitempty"`
	HighlightOwn      bool                     `json:"highlight_own,omitempty"`
	HighlightMention  bool                     `json:"highlight_mention,omitempty"`
	IgnoreNicks       bool                     `json:"ignore_nicks,omitempty"`
	IgnoreTexts       bool                     `json:"ignore_texts,omitempty"`
	IgnoreFonts       bool                     `json:"ignore_fonts,omitempty"`
	TransliterateMode int                      `json:"transliterate_mode,omitempty"` // 0 default, 1 on, 2 off
	TimeShow          int                      `json:"time_show"`                    // -1 = global default
	StatusIndex       int                      `json:"status_index,omitempty"`
	InfoMessage       string                   `json:"info_message,omitempty"`
	MyStatus          string                   `json:"my_status,omitempty"`
	EventsEnabled     bool                     `json:"events_enabled,omitempty"`
	Events            map[string]EventOverride `json:"events,omitempty"`
}

func DefaultUserSettings(cfg *settings.Settings) UserSettings {
	return UserSettings{
		Theme:         cfg.DefaultTheme,
		TimeShow:      -1,
		EventsEnabled: true,
		NickStyle:     Style{Font: "Tahoma", Bold: true, Size: 14},
		TextStyle:     Style{Font: "Arial", Bold: false, Size: 14},
	}
}

func LoadUserSettings(raw string, cfg *settings.Settings) UserSettings {
	us := DefaultUserSettings(cfg)
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), &us)
	}
	return us
}

func (us UserSettings) JSON() string {
	b, _ := json.Marshal(us)
	return string(b)
}

// GuestSessionData is stored in sessions.data_json for non-registered users.
type GuestSessionData struct {
	Settings *UserSettings `json:"guest_settings,omitempty"`
	Ignore   []string      `json:"ignore,omitempty"`
}

// AllowedFonts, AllowedColors and AllowedBackgrounds mirror the old skin
// palettes from __skin0.php.
var AllowedFonts = []string{
	"Arial", "Times New Roman", "MS Sans Serif", "MS Serif", "Tahoma",
	"Verdana", "System", "Fixedsys", "Courier New",
}

// AllowedThemes are the CSS themes implemented by the frontend.
var AllowedThemes = []string{"def"}

func NormalizeTheme(theme, fallback string) string {
	if theme == "" {
		theme = fallback
	}
	if contains(AllowedThemes, theme) {
		return theme
	}
	if contains(AllowedThemes, fallback) {
		return fallback
	}
	return "def"
}

var AllowedColors = []string{
	"#000000", "#444444", "#777777", "#aaaaaa", "#880000", "#aa0000", "#aa0055",
	"#bb6677", "#aa5500", "#bb7722", "#aa9900", "#aa9955", "#667700", "#006600",
	"#006655", "#337733", "#009900", "#559955", "#669988", "#5599aa", "#0088aa",
	"#0055aa", "#000099", "#0000bb", "#5500aa", "#665588", "#aa55aa", "#772277",
}

var AllowedNickBackgrounds = []string{
	"", "#ffffff", "#eeeeee", "#dddddd", "#ffeeee", "#eeffee", "#eeeeff", "#ffffee",
	"#ffeeff", "#eeffff", "#ffdddd", "#ddffdd", "#ddddff", "#ffffdd", "#ffddff",
	"#ddffff", "#ddeeee", "#eeddee", "#eeeedd", "#ddddee", "#ddeedd", "#eedddd",
}

var AllowedTextBackgrounds = []string{
	"", "#ffffff", "#ffeeee", "#eeffee", "#eeeeff", "#ffffee", "#ffeeff", "#eeffff", "#eeeeee",
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if strings.EqualFold(x, v) {
			return true
		}
	}
	return false
}

// SanitizeUserSettings enforces permission thresholds and safe values. It is
// used both when a user saves their profile and when rendering styles.
func SanitizeUserSettings(us *UserSettings, access int, cfg *settings.Settings) {
	d := DefaultUserSettings(cfg)
	us.Theme = NormalizeTheme(us.Theme, d.Theme)
	sanitizeStyle(&us.NickStyle, d.NickStyle, access, cfg, true)
	sanitizeStyle(&us.TextStyle, d.TextStyle, access, cfg, false)
	if us.TimeShow < -1 || us.TimeShow > 2 {
		us.TimeShow = -1
	}
	if len([]rune(us.InfoMessage)) > 200 {
		us.InfoMessage = string([]rune(us.InfoMessage)[:200])
	}
	if !cfg.HasRight(access, "my_status") {
		us.MyStatus = ""
	}
	if len([]rune(us.MyStatus)) > 200 {
		us.MyStatus = string([]rune(us.MyStatus)[:200])
	}
	if us.TransliterateMode != 0 && us.TransliterateMode != 1 && us.TransliterateMode != 2 {
		us.TransliterateMode = 0
	}
}

func sanitizeStyle(st *Style, def Style, access int, cfg *settings.Settings, nick bool) {
	prefix := "t"
	if nick {
		prefix = "n"
	}
	hasFont := cfg.HasRight(access, prefix+"f")
	hasWeight := cfg.HasRight(access, prefix+"w")
	hasSize := cfg.HasRight(access, prefix+"s")
	hasColor := cfg.HasRight(access, prefix+"ct")
	hasBg := cfg.HasRight(access, prefix+"cf")
	big := cfg.HasRight(access, "bignick")
	if !nick {
		big = cfg.HasRight(access, "bigtext")
	}
	if !hasFont || !contains(AllowedFonts, st.Font) {
		st.Font = def.Font
	}
	if !hasWeight {
		st.Bold = def.Bold
	}
	if !hasSize {
		st.Size = def.Size
	} else {
		if st.Size == 0 {
			st.Size = def.Size
		}
		maxSize := 24
		if big {
			maxSize = 60
		}
		if st.Size < 8 {
			st.Size = 8
		}
		if st.Size > maxSize {
			st.Size = maxSize
		}
	}
	if !hasColor || !contains(AllowedColors, st.Color) {
		st.Color = def.Color
	}
	bgs := AllowedTextBackgrounds
	if nick {
		bgs = AllowedNickBackgrounds
	}
	if !hasBg || (st.Background != "" && !contains(bgs, st.Background)) {
		st.Background = ""
	}
}
