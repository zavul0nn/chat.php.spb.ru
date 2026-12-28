package server

import (
	"bytes"
	"html/template"
	"strings"
	"testing"

	"chat.php.spb/internal/domain"
	"chat.php.spb/internal/settings"
)

func TestPublicPagesTemplatesParseAndRender(t *testing.T) {
	templates, err := loadTemplates()
	if err != nil {
		t.Fatalf("loadTemplates: %v", err)
	}
	cases := map[string]struct {
		data    map[string]any
		contain []string
	}{
		"login": {
			data: map[string]any{
				"Title": "CHAT.PHP.SPB.RU", "ShowGuestLogin": true,
				"OnlineNicks": []string{"Алиса"}, "OnlineCount": 1, "CanRegister": true,
				"Talklog": []talklogRow{{
					TimeText: "12:34:56", TimeFull: "27.12.2026 12:34:56",
					Kind: "public", Nick: "Алиса",
					HTML: template.HTML("Привет <b>мир</b>"),
				}},
			},
			contain: []string{"Лента чата", "Алиса", "Привет <b>мир</b>", "kenigs.info"},
		},
		"people": {
			data: map[string]any{
				"Title": "Люди", "Query": "ал", "Total": 1,
				"Users": []publicPeopleRow{{
					ID: 1, Nick: "Алиса", Name: "Алиса", URL: "/user?nick=%D0%90%D0%BB%D0%B8%D1%81%D0%B0",
					Online: true, CreatedAt: 1700000000,
				}},
				"Pager": newAdminPager("/people", "ал", 1, peoplePageSize, 1),
			},
			contain: []string{"Люди", "Алиса", "/user?nick=%D0%90", "да"},
		},
		"user": {
			data: map[string]any{
				"Title": "Анкета: Алиса",
				"Target": publicProfileView{
					ID: 1, Nick: "Алиса", Online: true, CreatedAt: 1700000000,
					Profile: domain.Profile{
						Name: "Алиса", Sex: 2, PublicEmail: "alice@example.com", About: "О себе\nвторая строка",
					},
					SexLabel: "женский", HasProfile: true,
				},
			},
			contain: []string{"Анкета: Алиса", "женский", "alice@example.com", "/admin/users/1"},
		},
		"my_messages": {
			data: map[string]any{
				"Title": "Мои сообщения",
				"Messages": []myMessageRow{{
					TimeText: "27.12.2026 11:00", Room: "main", KindLabel: "Сообщение",
					HTML: template.HTML("Привет <b>мир</b>"),
				}},
			},
			contain: []string{"Мои сообщения", "Привет <b>мир</b>", "27.12.2026 11:00"},
		},
	}
	for name, tc := range cases {
		tmpl, ok := templates[name]
		if !ok {
			t.Fatalf("template %q was not loaded", name)
		}
		data := adminTestBase(name, "", settings.Defaults().Rights)
		for k, v := range tc.data {
			data[k] = v
		}
		var buf bytes.Buffer
		if err := tmpl.ExecuteTemplate(&buf, "layout", data); err != nil {
			t.Fatalf("render %s: %v", name, err)
		}
		out := buf.String()
		for _, want := range tc.contain {
			if !strings.Contains(out, want) {
				t.Errorf("render %s: output does not contain %q", name, want)
			}
		}
	}
}

func TestChatTemplateRendersFormatBarAndHoliday(t *testing.T) {
	templates, err := loadTemplates()
	if err != nil {
		t.Fatalf("loadTemplates: %v", err)
	}
	tmpl, ok := templates["chat"]
	if !ok {
		t.Fatal("chat template was not loaded")
	}
	data := adminTestBase("chat", "", settings.Defaults().Rights)
	data["Title"] = "CHAT.PHP.SPB.RU"
	data["Nick"] = "Алиса"
	data["Access"] = 0
	data["Room"] = "main"
	data["Holiday"] = "1 Января - Новый Год"
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "chat", data); err != nil {
		t.Fatalf("render chat: %v", err)
	}
	out := buf.String()
	for _, want := range []string{"holiday-banner", "1 Января - Новый Год", "format-bar", "Транслит"} {
		if !strings.Contains(out, want) {
			t.Errorf("chat output does not contain %q", want)
		}
	}
}
