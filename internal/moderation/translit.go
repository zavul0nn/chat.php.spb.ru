package moderation

import (
	"regexp"
	"strings"
)

var translitCombos = [][2]string{
	{"Sch", "Щ"}, {"SCH", "Щ"}, {"ScH", "Щ"}, {"SCh", "Щ"}, {"sch", "щ"},
	{"Jo", "Ё"}, {"JO", "Ё"}, {"jo", "ё"},
	{"Zh", "Ж"}, {"ZH", "Ж"}, {"zh", "ж"},
	{"Ch", "Ч"}, {"CH", "Ч"}, {"ch", "ч"},
	{"Sh", "Ш"}, {"SH", "Ш"}, {"sh", "ш"},
	{"##", "Ъ"}, {"''", "Ь"},
	{"Eh", "Э"}, {"EH", "Э"}, {"eh", "э"},
	{"Ju", "Ю"}, {"JU", "Ю"}, {"ju", "ю"},
	{"Yu", "Ю"}, {"YU", "Ю"}, {"yu", "ю"},
	{"YA", "Я"}, {"Ya", "Я"}, {"ya", "я"},
	{"Ja", "Я"}, {"JA", "Я"}, {"ja", "я"},
}

// The old transliteration maps Latin letters to visually similar Cyrillic
// letters ("Privet" -> "Привет"), not by keyboard layout.
var translitSingle = map[rune]rune{}

func init() {
	src := "QWERTYUIOPASDFGHJKLZCVBNMqwertyuiopasdfghjklzcvbnm'#"
	dst := "КВЕРТЫУИОПАСДФГХЙКЛЗЦВБНМквертыуиопасдфгхйклзцвбнмьъ"
	s, d := []rune(src), []rune(dst)
	for i := 0; i < len(s) && i < len(d); i++ {
		translitSingle[s[i]] = d[i]
	}
}

var translitWordRe = regexp.MustCompile(`[A-Za-z][A-Za-z~'#!]*`)

// Transliterate converts Latin words to Cyrillic the way the old chat did.
// Words for which skip returns true (for example nicknames of online users)
// are left untouched.
func Transliterate(text string, skip func(string) bool) string {
	return translitWordRe.ReplaceAllStringFunc(text, func(w string) string {
		if skip != nil && skip(w) {
			return w
		}
		return transliterateWord(w)
	})
}

func transliterateWord(w string) string {
	for _, pair := range translitCombos {
		w = strings.ReplaceAll(w, pair[0], pair[1])
	}
	var b strings.Builder
	for _, r := range w {
		if c, ok := translitSingle[r]; ok {
			b.WriteRune(c)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}
