package server

import "testing"

func TestParseServiceLinks(t *testing.T) {
	lines := []string{
		"# комментарий",
		"Люди | /people | Каталог анкет",
		"Сайт | https://example.com | Внешняя ссылка",
		"Плохая | javascript:alert(1) | нельзя",
		"Без URL",
		" Почта | mailto:user@example.com ",
		"",
	}
	links := parseServiceLinks(lines)
	if len(links) != 3 {
		t.Fatalf("links = %#v", links)
	}
	if links[0].Title != "Люди" || links[0].URL != "/people" || links[0].Description != "Каталог анкет" {
		t.Fatalf("first link = %#v", links[0])
	}
	if links[1].URL != "https://example.com" || links[2].URL != "mailto:user@example.com" {
		t.Fatalf("external links = %#v", links)
	}
}

func TestParseServiceCommandsFiltersAccess(t *testing.T) {
	lines := []string{
		"Пинг | /ping | 0 | Задержка",
		"Кик | /kick nick | 500",
		"Владелец | /clear | 1000 | Очистить",
		"Плохие права | /bad | nope | Нельзя",
		"Без команды | ",
	}
	normal := parseServiceCommands(lines, 0)
	if len(normal) != 1 || normal[0].Command != "/ping" {
		t.Fatalf("normal commands = %#v", normal)
	}
	mod := parseServiceCommands(lines, 500)
	if len(mod) != 2 || mod[1].Title != "Кик" {
		t.Fatalf("moderator commands = %#v", mod)
	}
	owner := parseServiceCommands(lines, 1000)
	if len(owner) != 3 || owner[2].MinAccess != 1000 {
		t.Fatalf("owner commands = %#v", owner)
	}
}
