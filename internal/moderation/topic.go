package moderation

import (
	"html"
	"regexp"
	"strings"

	"github.com/microcosm-cc/bluemonday"
)

var (
	topicBasic    *bluemonday.Policy
	topicExtended *bluemonday.Policy
	tagRe         = regexp.MustCompile(`<[^>]*>`)
	spaceRe       = regexp.MustCompile(`\s+`)
)

func init() {
	basic := bluemonday.NewPolicy()
	basic.AllowElements("u", "i", "b", "p", "li", "ul", "ol", "br", "hr",
		"big", "small", "h2", "h3", "h4", "center", "strong", "em", "s",
		"code", "pre", "blockquote", "a")
	basic.AllowAttrs("href", "title").OnElements("a")
	basic.AllowURLSchemes("http", "https", "mailto")
	basic.RequireNoFollowOnLinks(true)
	topicBasic = basic

	ext := bluemonday.UGCPolicy()
	ext.AllowElements("center", "big", "small", "font", "h2", "h3", "h4",
		"div", "span", "table", "thead", "tbody", "tr", "td", "th")
	ext.AllowAttrs("align", "valign", "colspan", "rowspan", "border",
		"cellpadding", "cellspacing", "width").OnElements("table", "tr", "td", "th")
	ext.AllowAttrs("color", "size").OnElements("font")
	topicExtended = ext
}

// SanitizeTopic sanitizes a topic posted with /topic or /htmltopic. Plain
// text (without markup) is formatted like a normal message, including links
// and smileys. The extended policy allows more HTML for high-level admins, but
// scripts and event handlers are always removed.
func SanitizeTopic(raw string, extended bool) (htmlOut, textOut string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", ""
	}
	if strings.Contains(raw, "<") {
		if extended {
			htmlOut = topicExtended.Sanitize(raw)
		} else {
			htmlOut = topicBasic.Sanitize(raw)
		}
	} else {
		fm, err := FormatMessage(raw, FormatConfig{
			MaxText: 4000, MaxHTML: 20000, MaxSmiles: 50, MaxURLs: 50,
			UnlimitedSmiles: true, ParseURLs: true, ParseSmiles: true,
		})
		if err == nil {
			htmlOut = fm.HTML
		}
	}
	if htmlOut == "" {
		return "", ""
	}
	return htmlOut, PlainFromHTML(htmlOut)
}

func PlainFromHTML(s string) string {
	s = strings.ReplaceAll(s, "<br>", " ")
	s = strings.ReplaceAll(s, "<br/>", " ")
	s = strings.ReplaceAll(s, "<br />", " ")
	s = tagRe.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)
	s = spaceRe.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}
