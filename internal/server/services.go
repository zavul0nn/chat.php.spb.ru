package server

import (
	"net/url"
	"strconv"
	"strings"
)

type serviceLinkView struct {
	Title       string
	URL         string
	Description string
}

type serviceCommandView struct {
	Title       string
	Command     string
	MinAccess   int
	Description string
}

func validServiceURL(raw string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return false
	}
	if strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, "//") {
		return true
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return false
	}
	switch strings.ToLower(parsed.Scheme) {
	case "http", "https":
		return parsed.Host != ""
	case "mailto":
		return parsed.Opaque != ""
	default:
		return false
	}
}

func parseServiceLinks(lines []string) []serviceLinkView {
	links := make([]serviceLinkView, 0, len(lines))
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "|", 3)
		if len(parts) < 2 {
			continue
		}
		title := strings.TrimSpace(parts[0])
		href := strings.TrimSpace(parts[1])
		if title == "" || !validServiceURL(href) {
			continue
		}
		description := ""
		if len(parts) == 3 {
			description = strings.TrimSpace(parts[2])
		}
		links = append(links, serviceLinkView{Title: title, URL: href, Description: description})
	}
	return links
}

func parseServiceCommands(lines []string, access int) []serviceCommandView {
	commands := make([]serviceCommandView, 0, len(lines))
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "|", 4)
		if len(parts) < 2 {
			continue
		}
		title := strings.TrimSpace(parts[0])
		command := strings.TrimSpace(parts[1])
		if title == "" || command == "" {
			continue
		}
		minAccess := 0
		if len(parts) >= 3 && strings.TrimSpace(parts[2]) != "" {
			n, err := strconv.Atoi(strings.TrimSpace(parts[2]))
			if err != nil || n < 0 || n > 1001 {
				continue
			}
			minAccess = n
		}
		if access < minAccess {
			continue
		}
		description := ""
		if len(parts) >= 4 {
			description = strings.TrimSpace(parts[3])
		}
		commands = append(commands, serviceCommandView{
			Title: title, Command: command, MinAccess: minAccess, Description: description,
		})
	}
	return commands
}
