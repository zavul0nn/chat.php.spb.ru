package server

import (
	"fmt"
	"html/template"
	"io/fs"
	"strings"
	"time"

	"chat.php.spb/internal/domain"
	webui "chat.php.spb/web"
)

var contentPages = []string{
	"login", "register", "forgot", "reset", "profile", "help", "message",
	"people", "user", "my_messages",
	"photos", "photo",
	"graphic_nick", "ratings", "my_stats", "news",
	"my_smiles",
	"commands",
	"rules",
	"banlist",
	"zags", "marriage_certificate",
	"admin", "admin_users", "admin_user", "admin_bans", "admin_admins",
	"admin_rights", "admin_settings", "admin_stats", "admin_log", "admin_rooms",
	"admin_user_settings",
	"admin_news",
	"admin_rules",
	"admin_zags",
	"admin_private",
}

func loadTemplates() (map[string]*template.Template, error) {
	funcs := template.FuncMap{
		"fmtdate": func(ts int64) string {
			if ts <= 0 {
				return "—"
			}
			return time.Unix(ts, 0).Format("02.01.2006 15:04")
		},
		"fmtunix": func(ts int64) string {
			if ts <= 0 {
				return "—"
			}
			return time.Unix(ts, 0).Format("02.01.2006")
		},
		"inc":            func(n int) int { return n + 1 },
		"lower":          strings.ToLower,
		"themeLabel":     domain.ThemeLabel,
		"marriageStatus": marriageStatusLabel,
	}
	res := map[string]*template.Template{}
	base, err := template.New("layout").Funcs(funcs).ParseFS(webui.FS, "templates/layout.html")
	if err != nil {
		return nil, fmt.Errorf("parse layout: %w", err)
	}
	// The admin navigation partial is parsed into the shared base so every
	// page template can use it (admin pages include it explicitly).
	if _, err := fs.Stat(webui.FS, "templates/admin_nav.html"); err == nil {
		if _, err := base.ParseFS(webui.FS, "templates/admin_nav.html"); err != nil {
			return nil, fmt.Errorf("parse admin nav: %w", err)
		}
	}
	if _, err := fs.Stat(webui.FS, "templates/photo_grid.html"); err == nil {
		if _, err := base.ParseFS(webui.FS, "templates/photo_grid.html"); err != nil {
			return nil, fmt.Errorf("parse photo grid: %w", err)
		}
	}
	for _, page := range contentPages {
		path := "templates/" + page + ".html"
		if _, err := fs.Stat(webui.FS, path); err != nil {
			continue
		}
		clone, err := base.Clone()
		if err != nil {
			return nil, fmt.Errorf("clone layout for %s: %w", page, err)
		}
		if _, err := clone.ParseFS(webui.FS, path); err != nil {
			return nil, fmt.Errorf("parse template %s: %w", page, err)
		}
		res[page] = clone
	}
	if _, err := fs.Stat(webui.FS, "templates/chat.html"); err == nil {
		body, err := fs.ReadFile(webui.FS, "templates/chat.html")
		if err != nil {
			return nil, fmt.Errorf("read chat template: %w", err)
		}
		t, err := template.New("chat").Funcs(funcs).Parse(string(body))
		if err != nil {
			return nil, fmt.Errorf("parse chat template: %w", err)
		}
		res["chat"] = t
	}
	return res, nil
}
