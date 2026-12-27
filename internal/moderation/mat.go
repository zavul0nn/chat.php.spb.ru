package moderation

import (
	"regexp"
	"strings"
	"unicode"
)

var (
	matRe1 = regexp.MustCompile(`(?i)` +
		`[nн][иеie][hхx][уyu][йyяij]|` +
		`[hхx][уyu][eеЁ][tlvлвт]|` +
		`[hхx][уyu][йyijoeоеёЁ]+[vwbв][oiоы]|` +
		`[pп][ieие][dдg][eaoеао][rpр]|` +
		`[scс][yuу][kк][aiuаи]|` +
		`[scс][yuу][4ч][кk]|` +
		`[3zsз][aа][eiе][bpб][iи]|` +
		`[^н][eе][bpб][aа][lл]|` +
		`fuck|xyu|хуй|` +
		`[pп][iи][zsз3сs][dд][аеуоaeuo]|` +
		`[z3ж]h?[оo][pп][aаyуыiеe]`)

	matRe2 = regexp.MustCompile(`(?i)` +
		` [hхx][уyu][йyяij]|` +
		` л *о *х |` +
		` [бb6][лl]([яy]|ay)|` +
		` [eiе][bpб][iи]|` +
		` [eiе][bpб][aeаеёЁ][tlnтлн]|` +
		` п *и *з *д|` +
		` м *у *д *а|` +
		` залуп`)
)

// NormalizeMatInput lowercases text, strips punctuation, collapses repeated
// characters and keeps letters/digits/colons/spaces like the old detector.
func NormalizeMatInput(s string) string {
	low := strings.ToLower(s)
	var b strings.Builder
	var prev rune
	first := true
	for _, r := range low {
		if !(unicode.IsLetter(r) && (unicode.Is(unicode.Latin, r) || unicode.Is(unicode.Cyrillic, r)) ||
			(r >= '0' && r <= '9') || r == ':' || r == ' ') {
			continue
		}
		if !first && r == prev {
			continue
		}
		b.WriteRune(r)
		prev = r
		first = false
	}
	return b.String()
}

func joinSingleLetterRuns(s string) string {
	fields := strings.Split(s, " ")
	var out []string
	for i := 0; i < len(fields); {
		if len([]rune(fields[i])) != 1 {
			out = append(out, fields[i])
			i++
			continue
		}
		j := i
		for j < len(fields) && len([]rune(fields[j])) == 1 {
			j++
		}
		if j-i >= 2 {
			out = append(out, strings.Join(fields[i:j], ""))
		} else {
			out = append(out, fields[i:j]...)
		}
		i = j
	}
	return strings.Join(out, " ")
}

// MatCount returns the number of obscene roots found in text and the matched
// fragments.
func MatCount(text string) (int, []string) {
	norm := NormalizeMatInput(text)
	withoutSpaces := strings.ReplaceAll(norm, " ", "")
	wrapped := " " + withoutSpaces + " "
	m1 := matRe1.FindAllString(wrapped, -1)
	spaced := joinSingleLetterRuns(norm)
	m2 := matRe2.FindAllString(" "+spaced+" ", -1)
	all := append(append([]string{}, m1...), m2...)
	return len(all), all
}
