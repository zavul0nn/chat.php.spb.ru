package server

import (
	"bytes"
	"html/template"
	"strings"
	"testing"

	"chat.php.spb/internal/domain"
	"chat.php.spb/internal/settings"
	"chat.php.spb/internal/store"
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
				"Themes":      domain.AllowedThemes,
				"OnlineNicks": []string{"Алиса"}, "OnlineCount": 1, "CanRegister": true,
				"Talklog": []talklogRow{{
					TimeText: "12:34:56", TimeFull: "27.12.2026 12:34:56",
					Kind: "public", Nick: "Алиса",
					HTML: template.HTML("Привет <b>мир</b>"),
				}},
			},
			contain: []string{"Лента чата", "Алиса", "Привет <b>мир</b>", "kenigs.info", "Тема:", "Оранжевая"},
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
				"Photos":             []profilePhotoView{},
				"PhotoTarget":        photoTargetView{ID: 1, Nick: "Алиса", GalleryURL: "/photos?nick=%D0%90%D0%BB%D0%B8%D1%81%D0%B0"},
				"CanUploadPhotos":    false,
				"ProfileViewers":     []store.ProfileView{{ViewerNick: "Боб", Views: 1, LastViewedAt: 1700000000}},
				"ProfileViewsTotal":  2,
				"ProfileViewsUnique": 1,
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
		"photos": {
			data: map[string]any{
				"Title": "Фото в анкетах", "Mode": "gallery", "Sort": "all",
				"Photos": []profilePhotoView{{
					ProfilePhoto: store.ProfilePhoto{ID: 7, Nick: "Алиса", Comments: 1, Views: 2},
					ImageURL:     "/media/photo/7", LinkURL: "/photo?id=7", RatingText: "5.0",
				}},
				"PhotoStats":   store.PhotoGalleryStats{All: 1, Male: 1},
				"GalleryUsers": []store.PhotoGalleryUser{{UserID: 1, Nick: "Алиса", Count: 1}},
				"Pager":        newPhotoPager("all", 1, settings.Defaults().PhotoPerPage, 1),
			},
			contain: []string{"Фото в анкетах", "Алиса", "Топ"},
		},
		"photo": {
			data: map[string]any{
				"Title": "Фото Алиса",
				"Photo": profilePhotoView{
					ProfilePhoto: store.ProfilePhoto{ID: 7, Nick: "Алиса", VoteUsers: 1, VoteScore: 5, Views: 2},
					ImageURL:     "/media/photo/7", RatingText: "5.0", CreatedText: "27.12.2026",
				},
				"Comments":       []profilePhotoCommentView{},
				"MyVote":         0,
				"CanDeletePhoto": false,
				"CanComment":     false,
				"CanVote":        false,
				"PhotoOwner":     photoTargetView{ID: 1, Nick: "Алиса"},
			},
			contain: []string{"Фото: Алиса", "Оценка", "Комментарии"},
		},
		"graphic_nick": {
			data: map[string]any{
				"Title": "Графический ник", "Target": &store.User{ID: 1, Nick: "Алиса"},
				"TargetNick": "Алиса", "IsAdmin": false,
				"MaxFileKB": 20, "MaxWidth": 100, "MaxHeight": 20,
			},
			contain: []string{"Графический ник: Алиса", "Установить", "100×20"},
		},
		"ratings": {
			data: map[string]any{
				"Title": "Рейтинги пользователей", "Category": "time", "CategoryLabel": "Время онлайн",
				"Categories": ratingCategories, "Limits": ratingLimits, "Limit": 10,
				"Rows": []ratingRowView{{Rank: 1, Nick: "Алиса", ValueText: "1 ч 0 мин"}},
			},
			contain: []string{"Рейтинги пользователей", "Время в чате", "Алиса"},
		},
		"my_stats": {
			data: map[string]any{
				"Title": "Моя статистика",
				"User":  &store.User{Nick: "Алиса", LastLoginAt: 1700000000, LastIP: "1.2.3.4", LastHost: "host"},
				"Total": statsUserRowView{Joins: 2, Messages: 3, PrivateMessages: 1, BytesText: "1 КБ", OnlineText: "5 мин"},
				"Daily": []statsUserRowView{{Period: "2026-01-01", Messages: 3}}, "Monthly": []statsUserRowView{},
				"StatEnabled": true, "Personal": true,
			},
			contain: []string{"Моя статистика", "Алиса", "1.2.3.4", "Сообщений"},
		},
		"news": {
			data: map[string]any{
				"Title": "Новости", "NewsHTML": template.HTML("<b>Тестовая новость</b>"),
			},
			contain: []string{"Новости чата", "Тестовая новость"},
		},
		"admin_news": {
			data: map[string]any{
				"Title": "Новости", "AdminTab": "news", "NewsHTML": "<b>Тест</b>", "NewsMax": 20000,
			},
			contain: []string{"Новости чата", "Сохранить новости", "news_html"},
		},
		"my_smiles": {
			data: map[string]any{
				"Title": "Личные смайлы", "Count": 1, "Limit": 200,
				"Smiles": []personalSmileView{{Code: ":1/10:", Src: "/static/smiles/1/10.gif"}},
			},
			contain: []string{"Личные смайлы", ":1/10:", "Добавить"},
		},
		"commands": {
			data:    map[string]any{"Title": "Дополнительные команды"},
			contain: []string{"Дополнительные команды", "/bye", "/мороженное"},
		},
		"rules": {
			data: map[string]any{
				"Title": "Правила чата", "RulesHTML": template.HTML("<ol><li>Правило</li></ol>"),
			},
			contain: []string{"Правила чата", "Правило"},
		},
		"admin_rules": {
			data: map[string]any{
				"Title": "Правила чата", "AdminTab": "rules",
				"RulesHTML": "<ol><li>Правило</li></ol>", "RulesMax": 20000,
			},
			contain: []string{"Правила чата", "Сохранить правила", "rules_html"},
		},
		"zags": {
			data: map[string]any{
				"Title": "ЗАГС",
				"Current": &store.Marriage{
					ID: 5, ProposerID: 1, PartnerID: 2, ProposerNick: "Алиса",
					PartnerNick: "Боб", Status: "active", AnsweredAt: 1700000000,
				},
				"CurrentPartner": "Боб",
				"Marriages": []store.Marriage{{
					ID: 5, ProposerNick: "Алиса", PartnerNick: "Боб",
					Status: "active", AnsweredAt: 1700000000,
				}},
			},
			contain: []string{"Виртуальный ЗАГС", "Вы в браке с", "Боб", "Свидетельство"},
		},
		"marriage_certificate": {
			data: map[string]any{
				"Title": "Свидетельство о браке",
				"Marriage": &store.Marriage{
					ID: 5, ProposerNick: "Алиса", PartnerNick: "Боб",
					Status: "active", AnsweredAt: 1700000000, Message: "Привет",
				},
			},
			contain: []string{"Свидетельство о браке", "Алиса", "Боб", "Привет"},
		},
		"admin_zags": {
			data: map[string]any{
				"Title": "ЗАГС", "AdminTab": "zags",
				"Marriages": []store.Marriage{{
					ID: 5, ProposerNick: "Алиса", PartnerNick: "Боб",
					Status: "divorced", DivorceReason: "причина",
				}},
			},
			contain: []string{"ЗАГС", "Алиса", "развод", "причина"},
		},
		"banlist": {
			data: map[string]any{
				"Title": "Публичный банлист",
				"Bans": []publicBanView{{
					Nick: "Нарушитель", Reason: "спам", CreatedBy: "admin",
					ExpiresAt: 1700000000, Remaining: "5 мин",
				}},
			},
			contain: []string{"Публичный банлист", "Нарушитель", "спам", "5 мин"},
		},
		"admin_private": {
			data: map[string]any{
				"Title": "Приваты", "AdminTab": "private", "Online": 1, "Viewing": false,
			},
			contain: []string{"Просмотр личных сообщений", "Включить просмотр", "viewprivate"},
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
	data["ServiceLinks"] = []serviceLinkView{{Title: "Люди", URL: "/people", Description: "Каталог"}}
	data["ServiceCommands"] = []serviceCommandView{{Title: "Пинг", Command: "/ping"}}
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "chat", data); err != nil {
		t.Fatalf("render chat: %v", err)
	}
	out := buf.String()
	for _, want := range []string{"holiday-banner", "1 Января - Новый Год", "format-bar", "Транслит",
		"services-dialog", "service-command", "nick-menu"} {
		if !strings.Contains(out, want) {
			t.Errorf("chat output does not contain %q", want)
		}
	}
}
