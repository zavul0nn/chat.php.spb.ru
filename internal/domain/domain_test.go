package domain

import (
	"testing"
	"time"

	"chat.php.spb/internal/settings"
)

func TestNickValidation(t *testing.T) {
	cfg := settings.Defaults()
	if err := ValidateNick("Dima", &cfg); err != nil {
		t.Fatal(err)
	}
	if err := ValidateNick("Дима", &cfg); err != nil {
		t.Fatal(err)
	}
	if err := ValidateNick("ДимаAnd", &cfg); err == nil {
		t.Fatal("mixed alphabets must be rejected")
	}
	if err := ValidateNick(" ", &cfg); err == nil {
		t.Fatal("blank nick must be rejected")
	}
	if err := ValidateNick("Dima!!!!", &cfg); err == nil {
		t.Fatal("too many special characters must be rejected")
	}
}

func TestConfusableNick(t *testing.T) {
	if !SimilarNick("Dima", "D1ma") {
		t.Fatal("Dima and D1ma should be similar")
	}
	if !SimilarNick("сова", "coba") {
		t.Fatal("mixed-script lookalikes should be similar")
	}
}

func TestWildcard(t *testing.T) {
	if !MatchWildcard("*admin*", "SuperAdmin") {
		t.Fatal("wildcard should match")
	}
	if MatchWildcard("a|b", "c") {
		t.Fatal("alternatives should not match c")
	}
	if !MatchWildcard("10.0.0.?", "10.0.0.7") {
		t.Fatal("? should match one char")
	}
}

func TestStylePermissions(t *testing.T) {
	cfg := settings.Defaults()
	us := DefaultUserSettings(&cfg)
	us.NickStyle.Color = "#aa0000"
	us.NickStyle.Background = "#ffeeee"
	us.TextStyle.Font = "Georgia"
	SanitizeUserSettings(&us, 0, &cfg)
	if us.NickStyle.Color != "#aa0000" {
		t.Fatal("normal users may change nick color")
	}
	if us.NickStyle.Background != "" {
		t.Fatal("normal users must not change nick background")
	}
	if us.TextStyle.Font != "Arial" {
		t.Fatal("normal users must not change text font")
	}
}

func TestGradientStyleSanitization(t *testing.T) {
	cfg := settings.Defaults()
	us := DefaultUserSettings(&cfg)
	us.NickStyle.Color = "#aa0000"
	us.NickStyle.Color2 = "#0088aa"
	us.NickStyle.Color3 = "#559955"
	us.TextStyle.Color = "#000000"
	us.TextStyle.Color2 = "not-a-color"
	us.TextStyle.Color3 = "#0088aa"
	SanitizeUserSettings(&us, 0, &cfg)
	if us.NickStyle.Color2 != "#0088aa" || us.NickStyle.Color3 != "#559955" {
		t.Fatalf("valid nick gradient was cleared: %+v", us.NickStyle)
	}
	if us.TextStyle.Color2 != "" || us.TextStyle.Color3 != "" {
		t.Fatalf("invalid text gradient was kept: %+v", us.TextStyle)
	}
	us.TextStyle.Color2 = "#0088aa"
	us.TextStyle.Color3 = "#559955"
	SanitizeUserSettings(&us, 0, &cfg)
	if us.TextStyle.Color2 != "#0088aa" || us.TextStyle.Color3 != "#559955" {
		t.Fatalf("valid text gradient was cleared: %+v", us.TextStyle)
	}
}

func TestPersonalSmilesSanitization(t *testing.T) {
	cfg := settings.Defaults()
	us := DefaultUserSettings(&cfg)
	us.PersonalSmiles = []string{" :1/10: ", ":1/10:", "", ":qip/1:"}
	SanitizeUserSettings(&us, 0, &cfg)
	if len(us.PersonalSmiles) != 2 || us.PersonalSmiles[0] != ":1/10:" ||
		us.PersonalSmiles[1] != ":qip/1:" {
		t.Fatalf("personal smiles = %#v", us.PersonalSmiles)
	}
}

func TestInvisibleRequiresRight(t *testing.T) {
	cfg := settings.Defaults()
	us := DefaultUserSettings(&cfg)
	us.Invisible = true
	SanitizeUserSettings(&us, 999, &cfg)
	if us.Invisible {
		t.Fatal("invisible was kept without the invisible right")
	}
	us.Invisible = true
	SanitizeUserSettings(&us, 1000, &cfg)
	if !us.Invisible {
		t.Fatal("invisible was cleared for the owner level")
	}
}

func TestThemeLabelsAndAllowedThemes(t *testing.T) {
	if !IsAllowedTheme("def") || !IsAllowedTheme("orange") || IsAllowedTheme("unknown") {
		t.Fatalf("allowed themes = %#v", AllowedThemes)
	}
	if ThemeLabel("orange") == ThemeLabel("def") || ThemeLabel("orange") == "" {
		t.Fatalf("theme labels = %q / %q", ThemeLabel("def"), ThemeLabel("orange"))
	}
}

func TestLegacyPaletteExtensions(t *testing.T) {
	for _, font := range []string{"Georgia", "Impact", "Courier", "Courier New"} {
		if !contains(AllowedFonts, font) {
			t.Fatalf("font %q missing from allowed palette", font)
		}
	}
	for _, color := range []string{"#000000", "#ff8800", "#0088ff"} {
		if !contains(AllowedColors, color) {
			t.Fatalf("color %q missing from allowed palette", color)
		}
	}
	if !contains(AllowedTextBackgrounds, "#dddddd") {
		t.Fatal("legacy text background missing")
	}
}

func TestHolidayForDate(t *testing.T) {
	if got := HolidayForDate(time.Date(2026, time.January, 1, 12, 0, 0, 0, time.UTC)); got != "1 Января - Новый Год" {
		t.Fatalf("new year holiday = %q", got)
	}
	if got := HolidayForDate(time.Date(2026, time.January, 2, 12, 0, 0, 0, time.UTC)); got != "" {
		t.Fatalf("unexpected holiday: %q", got)
	}
}
