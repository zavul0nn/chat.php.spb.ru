package domain

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"chat.php.spb/internal/settings"
)

const (
	NickMinLen = 2
	NickMaxLen = 16
)

const nickSpecials = "_~!@^().-"

// NormalizeNickInput trims the nick and replaces spaces with underscores,
// matching the old chat's chatgo.php behavior.
func NormalizeNickInput(s string) string {
	return strings.ReplaceAll(strings.TrimSpace(s), " ", "_")
}

func IsLatinLetter(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
}

func IsCyrillicLetter(r rune) bool {
	return unicode.Is(unicode.Cyrillic, r)
}

func IsAllowedNickRune(r rune) bool {
	if IsLatinLetter(r) || IsCyrillicLetter(r) {
		return true
	}
	if r >= '0' && r <= '9' {
		return true
	}
	return strings.ContainsRune(nickSpecials, r)
}

// ValidateNick checks a nick against the old chat rules and the admin-editable
// limits from settings.
func ValidateNick(nick string, cfg *settings.Settings) error {
	if nick != strings.TrimSpace(nick) {
		return fmt.Errorf("ник не должен начинаться или заканчиваться пробелом")
	}
	n := utf8.RuneCountInString(nick)
	if n < NickMinLen || n > NickMaxLen {
		return fmt.Errorf("длина ника должна быть от %d до %d символов", NickMinLen, NickMaxLen)
	}
	hasLatin, hasCyr := false, false
	symbols, upper := 0, 0
	runes := []rune(nick)
	for _, r := range runes {
		if !IsAllowedNickRune(r) {
			return fmt.Errorf("в нике можно использовать только русские или только английские буквы, цифры и символы %s", nickSpecials)
		}
		if IsLatinLetter(r) {
			hasLatin = true
		}
		if IsCyrillicLetter(r) {
			hasCyr = true
		}
		if !IsLatinLetter(r) && !IsCyrillicLetter(r) && !(r >= '0' && r <= '9') {
			symbols++
		}
		if unicode.IsUpper(r) {
			upper++
		}
	}
	if hasLatin && hasCyr {
		return fmt.Errorf("в нике нельзя смешивать русские и английские буквы")
	}
	if cfg.NickMaxSymbols >= 0 && symbols > cfg.NickMaxSymbols {
		return fmt.Errorf("в нике можно использовать не более %d специальных символов", cfg.NickMaxSymbols)
	}
	if cfg.NickMaxUpper >= 0 && upper > cfg.NickMaxUpper {
		return fmt.Errorf("в нике можно использовать не более %d заглавных букв", cfg.NickMaxUpper)
	}
	if cfg.NickMaxRepeat >= 1 {
		run, prev := 1, rune(0)
		for i, r := range runes {
			lr := unicode.ToLower(r)
			if i > 0 && lr == prev {
				run++
			} else {
				run = 1
			}
			prev = lr
			if run > cfg.NickMaxRepeat {
				return fmt.Errorf("не повторяйте более %d раз один и тот же символ подряд в нике", cfg.NickMaxRepeat)
			}
		}
	}
	first := runes[0]
	switch cfg.NickFirstCharMode {
	case 0:
		if !IsLatinLetter(first) && !IsCyrillicLetter(first) {
			return fmt.Errorf("первый символ ника должен быть буквой")
		}
	case 1:
		if !IsLatinLetter(first) && !IsCyrillicLetter(first) && !(first >= '0' && first <= '9') {
			return fmt.Errorf("первый символ ника должен быть буквой или цифрой")
		}
	}
	return nil
}

// HasGuestPrefix reports whether a nick starts with the configured guest nick.
func HasGuestPrefix(nick, guestNick string) bool {
	if guestNick == "" {
		return false
	}
	return strings.HasPrefix(strings.ToLower(nick), strings.ToLower(guestNick))
}

// confusableClasses is a union-find table of characters that the old chat
// treated as visually similar. It is intentionally broader than exact legacy
// matching but keeps the same idea.
var confusableClasses = [][]rune{
	{'e', 'е', 'ё'},
	{'r', 'г'},
	{'t', 'т'},
	{'y', 'у'},
	{'u', 'и'},
	{'i', '1', 'l', '!'},
	{'o', 'о', '0'},
	{'p', 'р'},
	{'a', 'а'},
	{'s', '5'},
	{'g', 'д'},
	{'h', 'н'},
	{'k', 'к'},
	{'x', 'х', '%'},
	{'c', 'с'},
	{'v', 'u', 'и'},
	{'b', 'в', 'ь'},
	{'n', 'п', 'л'},
	{'m', 'м'},
	{'й', 'и', 'u'},
	{'ш', 'w', 'щ'},
	{'з', '3', 'э'},
	{'ъ', 'ь'},
	{'ч', '4'},
	{'~', '^'},
	{'б', '6'},
}

var confusableRoot map[rune]rune

func init() {
	// union-find over runes
	parent := map[rune]rune{}
	var find func(r rune) rune
	find = func(r rune) rune {
		p, ok := parent[r]
		if !ok || p == r {
			parent[r] = r
			return r
		}
		root := find(p)
		parent[r] = root
		return root
	}
	union := func(a, b rune) {
		ra, rb := find(a), find(b)
		if ra == rb {
			return
		}
		if ra < rb {
			parent[rb] = ra
		} else {
			parent[ra] = rb
		}
	}
	for _, class := range confusableClasses {
		if len(class) == 0 {
			continue
		}
		first := class[0]
		for _, r := range class[1:] {
			union(first, r)
		}
	}
	confusableRoot = map[rune]rune{}
	for r := range parent {
		confusableRoot[r] = find(r)
	}
}

// CanonicalNick returns a case-folded key where visually similar characters
// map to the same rune. Two nicks with equal keys are considered similar.
func CanonicalNick(nick string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(nick) {
		if c, ok := confusableRoot[r]; ok {
			b.WriteRune(c)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func SimilarNick(a, b string) bool {
	return CanonicalNick(a) == CanonicalNick(b)
}

// MatchWildcard matches s against a shell-like pattern where '*' matches any
// sequence and '?' matches one character. Alternatives separated by '|' are
// OR-ed. Matching is case-insensitive. Used for bad nick templates and ban
// masks.
func MatchWildcard(pattern, s string) bool {
	for _, alt := range strings.Split(pattern, "|") {
		if matchGlob(strings.ToLower(alt), strings.ToLower(s)) {
			return true
		}
	}
	return false
}

func matchGlob(pattern, s string) bool {
	p := []rune(pattern)
	t := []rune(s)
	pi, si := 0, 0
	star, match := -1, 0
	for si < len(t) {
		if pi < len(p) && (p[pi] == '?' || p[pi] == t[si]) {
			pi++
			si++
		} else if pi < len(p) && p[pi] == '*' {
			star = pi
			match = si
			pi++
		} else if star != -1 {
			pi = star + 1
			match++
			si = match
		} else {
			return false
		}
	}
	for pi < len(p) && p[pi] == '*' {
		pi++
	}
	return pi == len(p)
}

// BadNickMatch reports whether nick matches any whitespace-separated pattern
// from the admin's bad nickname list.
func BadNickMatch(list, nick string) bool {
	for _, pattern := range strings.Fields(list) {
		if MatchWildcard(pattern, nick) {
			return true
		}
	}
	return false
}
