package moderation

import (
	"errors"
	"html"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

var ErrEmptyMessage = errors.New("empty message")

type FormatConfig struct {
	MaxText         int
	MaxHTML         int
	MaxSmiles       int
	MaxURLs         int
	UnlimitedSmiles bool
	ParseURLs       bool
	ParseSmiles     bool
	Transliterate   bool
	KnownNick       func(string) bool
}

type FormattedMessage struct {
	HTML         string
	Plain        string
	Smiles       int
	URLs         int
	WasTruncated bool
}

type replacement struct {
	html string
	text string
}

var (
	shortcutRules = []struct {
		re   *regexp.Regexp
		repl string
	}{
		{regexp.MustCompile(`:\)+`), ":1/1:"},
		{regexp.MustCompile(`;\)+`), ":1/2:"},
		{regexp.MustCompile(`:-\)+`), ":1/3:"},
		{regexp.MustCompile(`=\)+|:-?D+`), ":1/4:"},
		{regexp.MustCompile(`:\(+`), ":1/6:"},
		{regexp.MustCompile(`:-\(+`), ":1/5:"},
		{regexp.MustCompile(`\$EURO`), "€"},
	}

	urlRe = regexp.MustCompile(`(?i)` +
		`(?:https?|ftp|telnet|irc|icq)://[^\s<>"']+` + `|` +
		`\b(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+(?:com|net|org|mil|inc|edu|gov|biz|info|aero|name|pro|coop|museum|arpa|[a-z]{2})\b(?::\d{1,5})?(?:/[^\s<>"']*)?` + `|` +
		`\b(?:25[0-5]|2[0-4]\d|1?\d?\d)(?:\.(?:25[0-5]|2[0-4]\d|1?\d?\d)){3}\b(?::\d{1,5})?(?:/[^\s<>"']*)?`)

	smileRe     = regexp.MustCompile(`(?i):([a-z0-9_-]{1,32})/([a-z0-9_-]{1,64}):`)
	markerRe    = regexp.MustCompile("\x1e(\\d+)\x1e")
	formatTagRe = regexp.MustCompile(`(?i)\[(/?)([biu])\]`)
)

// CleanMessage removes control characters, collapses spaces and truncates to
// maxRunes runes. It mirrors the old pre_msg().
func CleanMessage(raw string, maxRunes int) (string, bool) {
	if maxRunes <= 0 {
		maxRunes = 100000
	}
	var b strings.Builder
	lastSpace := false
	for _, r := range raw {
		if r == '\u00a0' || r == '\n' || r == '\r' || r == '\t' || r < 0x20 || r == 0x7f {
			r = ' '
		}
		if r == ' ' {
			if lastSpace || b.Len() == 0 {
				continue
			}
			lastSpace = true
		} else {
			lastSpace = false
		}
		b.WriteRune(r)
	}
	s := strings.TrimSpace(b.String())
	runes := []rune(s)
	truncated := false
	if len(runes) > maxRunes {
		runes = runes[:maxRunes]
		truncated = true
	}
	return strings.TrimSpace(string(runes)), truncated
}

func applyShortcuts(s string) string {
	for _, rule := range shortcutRules {
		s = rule.re.ReplaceAllString(s, rule.repl)
	}
	return s
}

func trimURLTrailing(s string) (string, string) {
	trimmed := strings.TrimRight(s, ".,;:!?)]}>»\"'")
	return trimmed, s[len(trimmed):]
}

// FormatMessage cleans, formats and safely renders a user message. The
// returned HTML contains only escaped user text plus server-built links and
// smile images.
func FormatMessage(raw string, cfg FormatConfig) (FormattedMessage, error) {
	var out FormattedMessage
	clean, truncated := CleanMessage(raw, cfg.MaxText)
	out.WasTruncated = truncated
	if clean == "" {
		return out, ErrEmptyMessage
	}
	work := applyShortcuts(clean)
	var repls []replacement
	addRepl := func(r replacement) string {
		idx := len(repls)
		repls = append(repls, r)
		return "\x1e" + strconv.Itoa(idx) + "\x1e"
	}

	if cfg.ParseURLs {
		var b strings.Builder
		last := 0
		for _, loc := range urlRe.FindAllStringIndex(work, -1) {
			s, e := loc[0], loc[1]
			if s < last {
				continue
			}
			if s > 0 {
				pr := []rune(work[:s])
				if len(pr) > 0 {
					p := pr[len(pr)-1]
					if unicode.IsLetter(p) || unicode.IsDigit(p) || p == '@' || p == '.' || p == '_' || p == '-' || p == '/' {
						continue
					}
				}
			}
			matched := work[s:e]
			trimmed, tail := trimURLTrailing(matched)
			if trimmed == "" {
				continue
			}
			if tail != "" {
				e -= len(tail)
			}
			if e < len(work) {
				r, _ := utf8DecodeRuneInString(work[e:])
				if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '.' || r == '-' || r == '_' {
					continue
				}
			}
			if !cfg.UnlimitedSmiles && (out.URLs >= cfg.MaxURLs || len([]rune(trimmed)) > 150) {
				b.WriteString(work[last:e])
				b.WriteString(addRepl(replacement{html: html.EscapeString(trimmed), text: trimmed}))
				last = e
				continue
			}
			href := trimmed
			lower := strings.ToLower(href)
			if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") &&
				!strings.HasPrefix(lower, "ftp://") && !strings.HasPrefix(lower, "telnet://") &&
				!strings.HasPrefix(lower, "irc://") && !strings.HasPrefix(lower, "icq://") {
				href = "http://" + href
			}
			href = strings.ReplaceAll(href, "+", "%20")
			anchor := `<a class="msg-link" href="` + html.EscapeString(href) +
				`" target="_blank" rel="noopener noreferrer nofollow">` + html.EscapeString(trimmed) + `</a>`
			b.WriteString(work[last:s])
			b.WriteString(addRepl(replacement{html: anchor, text: trimmed}))
			last = e
			out.URLs++
		}
		b.WriteString(work[last:])
		work = b.String()
	}

	if cfg.ParseSmiles {
		var b strings.Builder
		last := 0
		smileCount := 0
		for _, m := range smileRe.FindAllStringSubmatchIndex(work, -1) {
			s, e := m[0], m[1]
			if s < last {
				continue
			}
			code := work[s:e]
			gallery := strings.ToLower(work[m[2]:m[3]])
			file := strings.ToLower(work[m[4]:m[5]])
			smileCount++
			var r replacement
			if !cfg.UnlimitedSmiles && smileCount > cfg.MaxSmiles {
				r = replacement{html: "*", text: "*"}
			} else if gallery == "char" {
				n, err := strconv.Atoi(file)
				if err == nil && n >= 0 && n < len(CharSymbols) {
					ch := CharSymbols[n]
					r = replacement{html: html.EscapeString(ch), text: ch}
				} else {
					r = replacement{html: html.EscapeString(code), text: code}
				}
			} else if src, ok := SmileFile(gallery, file); ok {
				r = replacement{
					html: `<img class="smile" src="` + src + `" alt="` + html.EscapeString(code) + `" loading="lazy">`,
					text: code,
				}
			} else {
				r = replacement{html: html.EscapeString(code), text: code}
			}
			b.WriteString(work[last:s])
			b.WriteString(addRepl(r))
			last = e
		}
		b.WriteString(work[last:])
		work = b.String()
		out.Smiles = smileCount
	}

	// Legacy panel formatting: [b], [i] and [u]. Tags are replaced with
	// markers before transliteration so the transliterator never mangles them.
	work = formatTagRe.ReplaceAllStringFunc(work, func(tag string) string {
		match := formatTagRe.FindStringSubmatch(tag)
		if len(match) < 3 {
			return tag
		}
		name := strings.ToLower(match[2])
		htmlTag := "<" + name + ">"
		if match[1] == "/" {
			htmlTag = "</" + name + ">"
		}
		return addRepl(replacement{html: htmlTag, text: tag})
	})

	if cfg.Transliterate {
		work = Transliterate(work, cfg.KnownNick)
	}

	rendered := html.EscapeString(work)
	expand := func(s string, useHTML bool) string {
		return markerRe.ReplaceAllStringFunc(s, func(m string) string {
			sub := markerRe.FindStringSubmatch(m)
			idx, err := strconv.Atoi(sub[1])
			if err != nil || idx < 0 || idx >= len(repls) {
				return ""
			}
			if useHTML {
				return repls[idx].html
			}
			return repls[idx].text
		})
	}
	out.HTML = expand(rendered, true)
	out.Plain = strings.ReplaceAll(expand(work, false), "\x1e", "")
	return out, nil
}

func utf8DecodeRuneInString(s string) (rune, int) {
	for i, r := range s {
		return r, i
	}
	return 0, 0
}
