package server

import (
	"bytes"
	"net/http"
	"testing"

	"chat.php.spb/internal/domain"
	"chat.php.spb/internal/settings"
	"chat.php.spb/internal/store"
)

func TestAdminTemplatesParse(t *testing.T) {
	templates, err := loadTemplates()
	if err != nil {
		t.Fatalf("loadTemplates: %v", err)
	}
	for _, name := range []string{
		"admin", "admin_users", "admin_user", "admin_bans",
		"admin_admins", "admin_rights", "admin_log", "admin_user_settings",
	} {
		tmpl, ok := templates[name]
		if !ok {
			t.Errorf("template %q was not loaded", name)
			continue
		}
		if tmpl.Lookup("admin_nav") == nil {
			t.Errorf("template %q has no admin_nav partial", name)
		}
		if tmpl.Lookup("admin_pager") == nil {
			t.Errorf("template %q has no admin_pager partial", name)
		}
	}
}

func TestAdminRoutesRegister(t *testing.T) {
	mux := http.NewServeMux()
	(&Server{}).registerAdminRoutes(mux)
}

func TestAdminRightsCurated(t *testing.T) {
	seen := map[string]string{}
	for _, group := range adminRightGroups {
		for _, item := range group.Keys {
			if item.Label == "" {
				t.Errorf("right %q has no Russian label", item.Key)
			}
			if previous, ok := seen[item.Key]; ok {
				t.Errorf("right %q is listed twice (%q and %q)", item.Key, previous, group.Title)
			}
			seen[item.Key] = group.Title
		}
	}
}

func TestAdminManagementGuards(t *testing.T) {
	srv := &Server{ownerNick: "owner"}
	owner := &store.User{Nick: "owner", Access: 0}
	owner2 := &store.User{Nick: "owner2", Access: 1000}
	high := &store.User{Nick: "high", Access: 900, EditLevel: 900, SuspendLevel: 900}
	mid := &store.User{Nick: "mid", Access: 300, EditLevel: 500, SuspendLevel: 200}
	low := &store.User{Nick: "low", Access: 100}
	regular := &store.User{Nick: "regular", Access: 50}
	blockedHigh := &store.User{Nick: "blocked", Access: 900, AdminBlocked: true}

	manage := []struct {
		name   string
		actor  *store.User
		access int
		target *store.User
		want   bool
	}{
		{"owner cannot manage owner", owner, 1000, owner, false},
		{"owner manages another owner-level user", owner, 1000, owner2, true},
		{"owner manages admin", owner, 1000, high, true},
		{"owner-level non-owner manages lower", owner2, 1000, high, true},
		{"higher admin manages lower", high, 900, mid, true},
		{"admin manages lower", mid, 300, low, true},
		{"lower admin cannot manage higher", mid, 300, high, false},
		{"equal non-owner levels denied", high, 900, &store.User{Nick: "high2", Access: 900}, false},
		{"blocked admin keeps stored-level protection", mid, 300, blockedHigh, false},
	}
	for _, tc := range manage {
		if got := srv.canManageUser(tc.actor, tc.access, tc.target); got != tc.want {
			t.Errorf("canManageUser %s: got %v, want %v", tc.name, got, tc.want)
		}
	}

	edit := []struct {
		name   string
		actor  *store.User
		access int
		target *store.User
		want   bool
	}{
		{"owner cannot edit owner", owner, 1000, owner, false},
		{"owner edits admin", owner, 1000, high, true},
		{"edit ceiling allows target", mid, 300, low, true},
		{"zero edit ceiling denies", low, 100, regular, false},
		{"target above edit ceiling denied", &store.User{Nick: "midlow", Access: 300, EditLevel: 150}, 300,
			&store.User{Nick: "above", Access: 200}, false},
		{"self edit denied", mid, 300, mid, false},
	}
	for _, tc := range edit {
		if got := srv.canEditAdmin(tc.actor, tc.access, tc.target); got != tc.want {
			t.Errorf("canEditAdmin %s: got %v, want %v", tc.name, got, tc.want)
		}
	}

	block := []struct {
		name   string
		actor  *store.User
		access int
		target *store.User
		want   bool
	}{
		{"owner cannot block owner", owner, 1000, owner, false},
		{"owner blocks admin", owner, 1000, high, true},
		{"suspend ceiling allows target", mid, 300, low, true},
		{"target above suspend ceiling denied", mid, 300, &store.User{Nick: "above", Access: 250, EditLevel: 0, SuspendLevel: 0}, false},
		{"zero suspend ceiling denies", low, 100, regular, false},
		{"self block denied", mid, 300, mid, false},
	}
	for _, tc := range block {
		if got := srv.canBlockAdmin(tc.actor, tc.access, tc.target); got != tc.want {
			t.Errorf("canBlockAdmin %s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func adminTestBase(page, tab string, rights map[string]int) map[string]any {
	return map[string]any{
		"SiteTitle": "CHAT.PHP.SPB.RU", "Title": page, "Page": page,
		"Theme": "def", "CSRF": "csrf", "Path": "/admin",
		"User": nil, "Nick": "", "Access": 1000, "Rights": rights,
		"FlashKind": "", "FlashText": "", "Error": "",
		"OnlineCount": 1, "CanRegister": false, "IsOwner": true,
		"Year": 2026, "BrandLeft": "CHAT.", "BrandRight": "PHP",
		"HideNav": false, "AdminTab": tab,
	}
}

func TestAdminTemplatesRender(t *testing.T) {
	templates, err := loadTemplates()
	if err != nil {
		t.Fatalf("loadTemplates: %v", err)
	}
	cfg := settings.Defaults()
	cfg.Rights["custom_key"] = 42
	groups, extra := buildAdminRightsView(&cfg)
	rights := cfg.Rights
	profile := domain.Profile{Name: "Иван", BirthYear: 1980, Sex: 1, About: "О себе", AllowPasswordRecovery: true}
	blockedBy := "owner"

	cases := map[string]map[string]any{
		"admin": {},
		"admin_users": {
			"Users": []adminUserRow{
				{ID: 1, Nick: "owner", Level: 1000, Good: 1, Online: true, Email: "o@example.com", IsOwner: true},
				{ID: 2, Nick: "mod", Level: 0, Good: 3, AdminBlocked: true},
			},
			"Total": 120, "Query": "mod", "ShowEmail": true, "Cols": 8,
			"Pager": newAdminPager("/admin/users", "mod", 2, adminPageSize, 120),
		},
		"admin_user": {
			"Target": &store.User{
				ID: 2, Nick: "mod", Email: "mod@example.com", Access: 300,
				EditLevel: 100, SuspendLevel: 50, AdminBlocked: true,
				AdminBlockedBy: blockedBy, AdminBlockedAt: 1700000000,
				AdminNote: "заметка", AdminBy: "owner", AdminSince: 1690000000,
				Good: 2, LastIP: "1.2.3.4", LastHost: "host.example",
				CreatedAt: 1600000000, LastLoginAt: 1700000000, LastSeenAt: 1700000000,
			},
			"TargetLevel": 0, "TargetIsOwner": false, "Online": true,
			"ShowBase": true, "Profile": profile, "CanManage": true,
			"ShowProfileForm": true, "CanSettings": true, "CanEditGood": true, "CanResetPassword": true,
			"CanDelete": true, "CanBan": true, "BanURL": "/admin/bans?nick=mod",
			"PasswordMin": 8,
		},
		"admin_user_settings": {
			"Target":    &store.User{ID: 2, Nick: "mod"},
			"UserURL":   "/admin/users/2",
			"Settings":  domain.DefaultUserSettings(&cfg),
			"EventRows": buildProfileEventRows(domain.DefaultUserSettings(&cfg), &cfg),
			"Ignores":   []store.Ignore{{OwnerID: 2, TargetNick: "bad", CreatedAt: 1700000000}},
			"Statuses":  cfg.Statuses, "Themes": domain.AllowedThemes,
			"Fonts": domain.AllowedFonts, "Colors": domain.AllowedColors,
			"NickBGs": domain.AllowedNickBackgrounds, "TextBGs": domain.AllowedTextBackgrounds,
		},
		"admin_bans": {
			"Bans": []adminBanRow{
				{Ban: store.Ban{ID: 1, Nick: "*", Access: "*", Host: "1.2.3.4", BanLevel: 100,
					Reason: "флуд", CreatedBy: "owner", CreatedAt: 1700000000, ExpiresAt: 1800000000},
					Expired: false, CanDelete: true},
				{Ban: store.Ban{ID: 2, Nick: "bad", Access: "*", Host: "*", BanLevel: 10,
					Reason: "спам", CreatedBy: "mod", CreatedAt: 1600000000, ExpiresAt: 1650000000},
					Expired: true, CanDelete: false},
			},
			"CanAdd": true, "DefaultBanLevel": 1000, "MaxBanLevel": 1000,
			"MinutesMax": maxBanMinutes, "FormNick": "mod",
		},
		"admin_admins": {
			"Rows": []adminListRow{
				{User: store.User{ID: 1, Nick: "owner", AdminSince: 1600000000, AdminBy: "config"},
					Level: 1000, IsOwner: true, Online: true},
				{User: store.User{ID: 2, Nick: "mod", Access: 300, EditLevel: 100, SuspendLevel: 50,
					AdminBlocked: true, AdminBlockedBy: blockedBy, AdminBlockedAt: 1700000000,
					AdminNote: "note", AdminBy: "owner", AdminSince: 1600000000},
					Level: 0, CanEdit: true, CanUnblock: true, EditURL: "/admin/admins?edit=2"},
			},
			"CanModify": true, "CanPromote": true,
			"MaxAccess": 1000, "MaxEdit": 1000, "MaxSuspend": 1000, "PromoteAccess": 100,
			"EditTarget": &adminEditTarget{ID: 2, Nick: "mod", Access: 300, EditLevel: 100,
				SuspendLevel: 50, AdminNote: "note", AdminBlocked: true},
		},
		"admin_rights": {"Groups": groups, "Extra": extra},
		"admin_log": {
			"Entries": []adminLogRow{
				{AdminLogEntry: store.AdminLogEntry{ID: 1, CreatedAt: 1700000000, AdminNick: "owner",
					Action: "addban", Target: "bad|*|*", Details: "причина", IP: "1.2.3.4"},
					ActionLabel: "Добавление бана"},
			},
			"Total": 120, "Query": "", "Pager": newAdminPager("/admin/log", "", 1, adminPageSize, 120),
		},
	}
	cases["admin"]["UserCount"] = 10
	cases["admin"]["Online"] = []any{}
	cases["admin"]["ShowIP"] = true

	for name, extraData := range cases {
		tmpl, ok := templates[name]
		if !ok {
			t.Fatalf("template %q was not loaded", name)
		}
		data := adminTestBase(name, "users", rights)
		for k, v := range extraData {
			data[k] = v
		}
		var buf bytes.Buffer
		if err := tmpl.ExecuteTemplate(&buf, "layout", data); err != nil {
			t.Errorf("render %s: %v", name, err)
			continue
		}
		if buf.Len() == 0 {
			t.Errorf("render %s produced no output", name)
		}
	}
}
