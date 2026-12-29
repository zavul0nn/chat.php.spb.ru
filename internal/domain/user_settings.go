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
	Color2     string `json:"color2,omitempty"`
	Color3     string `json:"color3,omitempty"`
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
	PersonalSmiles    []string                 `json:"personal_smiles,omitempty"`
	Invisible         bool                     `json:"invisible,omitempty"`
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

// paletteUnion keeps the existing values first, so styles already selected by
// users remain valid, then appends additional values from a legacy palette.
func paletteUnion(base []string, extra string) []string {
	out := make([]string, 0, len(base))
	seen := make(map[string]bool, len(base))
	add := func(value string) {
		key := strings.ToLower(value)
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, value)
	}
	for _, value := range base {
		add(value)
	}
	for _, value := range strings.Split(extra, ",") {
		value = strings.TrimSpace(value)
		if value != "" {
			add(value)
		}
	}
	return out
}

// Extra palette values from the legacy KNG "Шрифты и цвета" module.
const (
	kngFonts = "Courier,Impact,Lucida Console,Wingdings,Algerian,Baskerville Old Face," +
		"Comic Sans MS,Georgia,Franklin Gothic Demi,Lucida Sans Unicode,Mistral," +
		"Monotype Corsiva,Arial Black,Franklin Gothic Medium Cond"
	kngColors = "#111111,#222222,#333333,#444444,#555555,#666666,#777777,#888888,#999999,#aaaaaa," +
		"#bbbbbb,#cccccc,#dddddd,#eeeeee,#ffffff,#110000,#220000,#330000,#440000,#550000," +
		"#660000,#770000,#880000,#990000,#aa0000,#bb0000,#cc0000,#dd0000,#ee0000,#ff0000," +
		"#001100,#002200,#003300,#004400,#005500,#006600,#007700,#008800,#009900,#00aa00," +
		"#00bb00,#00cc00,#00dd00,#00ee00,#00ff00,#000011,#000022,#000033,#000044,#000055," +
		"#000066,#000077,#000088,#000099,#0000aa,#0000bb,#0000cc,#0000dd,#0000ee,#0000ff," +
		"#111100,#222200,#333300,#444400,#555500,#666600,#777700,#888800,#999900,#aaaa00," +
		"#bbbb00,#cccc00,#dddd00,#eeee00,#ffff00,#110011,#220022,#330033,#440044,#550055," +
		"#660066,#770077,#880088,#990099,#aa00aa,#bb00bb,#cc00cc,#dd00dd,#ee00ee,#ff00ff," +
		"#001111,#002222,#003333,#004444,#005555,#006666,#007777,#008888,#009999,#00aaaa," +
		"#00bbbb,#00cccc,#00dddd,#00eeee,#00ffff,#221100,#442200,#663300,#884400,#aa5500," +
		"#cc6600,#ee7700,#ff8800,#220011,#440022,#660033,#880044,#aa0055,#cc0066,#ee0077," +
		"#ff0088,#002211,#004422,#006633,#008844,#00aa55,#00cc66,#00ee77,#00ff88,#112200," +
		"#224400,#336600,#448800,#55aa00,#66cc00,#77ee00,#88ff00,#110022,#220044,#330066," +
		"#440088,#5500aa,#6600cc,#7700ee,#8800ff,#001122,#002244,#003366,#004488,#0055aa," +
		"#0066cc,#0077ee,#0088ff"
	kngBackgrounds = "#ffffff,#eeeeee,#dddddd,#ffeeee,#eeffee,#eeeeff,#ffffee,#ffeeff,#eeffff," +
		"#ffdddd,#ddffdd,#ddddff,#ffffdd,#ffddff,#ddffff,#ddeeee,#eeddee,#eeeedd,#ddddee," +
		"#ddeedd,#eedddd"
)

// AllowedFonts, AllowedColors and AllowedBackgrounds mirror the old skin
// palettes from __skin0.php, extended with the KNG module's palette.
var AllowedFonts = paletteUnion([]string{
	"Arial", "Times New Roman", "MS Sans Serif", "MS Serif", "Tahoma",
	"Verdana", "System", "Fixedsys", "Courier New",
}, kngFonts)

// AllowedThemes are the CSS themes implemented by the frontend.
var AllowedThemes = []string{"def", "orange"}

// ThemeLabel returns the Russian name shown in theme selectors.
func ThemeLabel(theme string) string {
	switch theme {
	case "orange":
		return "Оранжевая"
	default:
		return "Стандартная"
	}
}

func IsAllowedTheme(theme string) bool {
	return contains(AllowedThemes, theme)
}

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

var AllowedColors = paletteUnion([]string{
	"#000000", "#444444", "#777777", "#aaaaaa", "#880000", "#aa0000", "#aa0055",
	"#bb6677", "#aa5500", "#bb7722", "#aa9900", "#aa9955", "#667700", "#006600",
	"#006655", "#337733", "#009900", "#559955", "#669988", "#5599aa", "#0088aa",
	"#0055aa", "#000099", "#0000bb", "#5500aa", "#665588", "#aa55aa", "#772277",
}, kngColors)

var AllowedNickBackgrounds = []string{
	"", "#ffffff", "#eeeeee", "#dddddd", "#ffeeee", "#eeffee", "#eeeeff", "#ffffee",
	"#ffeeff", "#eeffff", "#ffdddd", "#ddffdd", "#ddddff", "#ffffdd", "#ffddff",
	"#ddffff", "#ddeeee", "#eeddee", "#eeeedd", "#ddddee", "#ddeedd", "#eedddd",
}

var AllowedTextBackgrounds = paletteUnion([]string{
	"", "#ffffff", "#ffeeee", "#eeffee", "#eeeeff", "#ffffee", "#ffeeff", "#eeffff", "#eeeeee",
}, kngBackgrounds)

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
	us.PersonalSmiles = sanitizePersonalSmiles(us.PersonalSmiles)
	if us.Invisible && !cfg.HasRight(access, "invisible") {
		us.Invisible = false
	}
	if us.TransliterateMode != 0 && us.TransliterateMode != 1 && us.TransliterateMode != 2 {
		us.TransliterateMode = 0
	}
}

func sanitizePersonalSmiles(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, 0, len(in))
	seen := map[string]bool{}
	for _, raw := range in {
		code := strings.TrimSpace(raw)
		if code == "" || seen[code] {
			continue
		}
		seen[code] = true
		out = append(out, code)
		if len(out) >= 200 {
			break
		}
	}
	return out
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
		st.Color2 = ""
		st.Color3 = ""
	}
	if hasColor {
		if st.Color2 != "" && !contains(AllowedColors, st.Color2) {
			st.Color2 = ""
		}
		if st.Color3 != "" && !contains(AllowedColors, st.Color3) {
			st.Color3 = ""
		}
		if st.Color == "" || st.Color2 == "" {
			st.Color2 = ""
			st.Color3 = ""
		}
	}
	bgs := AllowedTextBackgrounds
	if nick {
		bgs = AllowedNickBackgrounds
	}
	if !hasBg || (st.Background != "" && !contains(bgs, st.Background)) {
		st.Background = ""
	}
}
