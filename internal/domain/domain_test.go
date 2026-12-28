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
