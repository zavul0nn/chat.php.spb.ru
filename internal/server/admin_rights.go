package server

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"chat.php.spb/internal/settings"
)

type adminRightKeyDef struct {
	Key   string
	Label string
}

type adminRightGroupDef struct {
	Title string
	Keys  []adminRightKeyDef
}

type adminRightField struct {
	Key   string
	Label string
	Value int
}

type adminRightsGroup struct {
	Title  string
	Fields []adminRightField
}

// adminRightGroups is the curated list of permission thresholds with Russian
// labels. Unknown keys that are present in settings are still shown in the
// "other keys" block as raw keys, so they stay editable.
var adminRightGroups = []adminRightGroupDef{
	{
		Title: "Админка и пользователи",
		Keys: []adminRightKeyDef{
			{"admin", "Вход в админку"},
			{"adminview", "Просмотр разделов админки"},
			{"admin_list", "Управление администраторами"},
			{"admin_chat", "Администрирование чата"},
			{"ip", "Просмотр IP и хоста"},
			{"banlist", "Просмотр списка банов"},
			{"addban", "Добавление бана"},
			{"delban", "Снятие бана"},
			{"viewaddban", "Уведомление о новых банах"},
			{"viewkick", "Уведомление о киках"},
			{"viewuserban", "Уведомление о банах пользователей"},
			{"viewadminban", "Уведомление о банах администраторов"},
			{"userlist", "Список пользователей"},
			{"userbase", "E-mail, IP и хост в анкетах"},
			{"usergood", "Изменение статуса good"},
			{"useredit", "Редактирование анкет"},
			{"usersetup", "Настройка пользователей"},
			{"userdelete", "Удаление пользователей"},
			{"usernewpass", "Смена пароля пользователям"},
			{"delstat", "Сброс статистики"},
		},
	},
	{
		Title: "Команды и модерация чата",
		Keys: []adminRightKeyDef{
			{"/who", "Команда /who"},
			{"/pingall", "Команда /pingall"},
			{"viewpingall", "Уведомления о /pingall"},
			{"alertmsg", "Команда /big — крупное сообщение"},
			{"/topic", "Команда /topic"},
			{"/htmltopic", "Команда /htmltopic (HTML)"},
			{"/op", "Команда /op (временный админ 300)"},
			{"/sop", "Команда /sop (временный админ 900)"},
			{"/deop", "Команда /deop"},
			{"/ignore", "Команда /ignore (тотальный игнор)"},
			{"/unignore", "Команда /unignore"},
			{"unignore", "Снятие игнора хоста"},
			{"/clear", "Команда /clear"},
			{"mute", "Команды /lock и /unlock (кляп)"},
			{"mute_skip", "Писать сквозь кляп"},
			{"invisible", "Невидимка (скрыт из списка онлайн)"},
			{"viewprivate", "Просмотр личных сообщений"},
			{"msgmaxsmile", "Без лимита смайлов и ссылок"},
			{"noidlekick", "Не кикать за простой"},
			{"limitadm", "Вход при полном лимите"},
			{"antiban", "Вход сквозь бан"},
			{"ignore", "Обход личного игнора"},
		},
	},
	{
		Title: "Оформление ника и текста",
		Keys: []adminRightKeyDef{
			{"nf", "Шрифт ника"},
			{"nw", "Жирность ника"},
			{"ns", "Размер ника"},
			{"nct", "Цвет ника"},
			{"ncf", "Фон ника"},
			{"tf", "Шрифт текста"},
			{"tw", "Жирность текста"},
			{"ts", "Размер текста"},
			{"tct", "Цвет текста"},
			{"tcf", "Фон текста"},
			{"bignick", "Большой ник"},
			{"bigtext", "Большой текст"},
			{"my_status", "Личный статус"},
		},
	},
	{
		Title: "Музыка",
		Keys: []adminRightKeyDef{
			{"music", "Управление музыкой: загрузка, разделы, заказы"},
		},
	},
}

func buildAdminRightsView(cfg *settings.Settings) ([]adminRightsGroup, []adminRightField) {
	known := map[string]bool{}
	groups := make([]adminRightsGroup, 0, len(adminRightGroups))
	for _, def := range adminRightGroups {
		group := adminRightsGroup{Title: def.Title}
		for _, item := range def.Keys {
			known[item.Key] = true
			if value, ok := cfg.Rights[item.Key]; ok {
				group.Fields = append(group.Fields, adminRightField{
					Key: item.Key, Label: item.Label, Value: value,
				})
			}
		}
		if len(group.Fields) > 0 {
			groups = append(groups, group)
		}
	}
	var extra []adminRightField
	for key, value := range cfg.Rights {
		if known[key] {
			continue
		}
		extra = append(extra, adminRightField{Key: key, Label: key, Value: value})
	}
	sort.Slice(extra, func(i, j int) bool { return extra[i].Key < extra[j].Key })
	return groups, extra
}

func (s *Server) handleAdminRightsGet(w http.ResponseWriter, r *http.Request) {
	_, _, ok := s.requireOwner(w, r)
	if !ok {
		return
	}
	groups, extra := buildAdminRightsView(s.set.Get())
	s.render(w, r, http.StatusOK, "admin_rights", map[string]any{
		"Title":    "Уровни прав",
		"AdminTab": "rights",
		"Groups":   groups,
		"Extra":    extra,
	})
}

func (s *Server) handleAdminRightsPost(w http.ResponseWriter, r *http.Request) {
	actor, _, ok := s.requireOwner(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	current := s.set.Get()
	next := s.set.Clone()
	updates := 0
	var changed []string
	for name, values := range r.PostForm {
		if !strings.HasPrefix(name, "right_") {
			continue
		}
		key := strings.TrimPrefix(name, "right_")
		if _, exists := current.Rights[key]; !exists {
			continue
		}
		if len(values) == 0 {
			continue
		}
		raw := strings.TrimSpace(values[0])
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 || n > 1001 {
			s.redirectWithFlash(w, r, "/admin/rights", "error",
				"Значение права "+key+" должно быть от 0 до 1001.")
			return
		}
		updates++
		if current.Rights[key] != n {
			changed = append(changed, fmt.Sprintf("%s: %d → %d", key, current.Rights[key], n))
		}
		next.Rights[key] = n
	}
	if updates == 0 {
		s.redirectWithFlash(w, r, "/admin/rights", "error", "Не передано ни одного значения прав.")
		return
	}
	if err := s.set.Replace(r.Context(), next); err != nil {
		s.log.Error("replace settings rights", "err", err)
		s.redirectWithFlash(w, r, "/admin/rights", "error", "Не удалось сохранить уровни прав.")
		return
	}
	sort.Strings(changed)
	details := "значения не изменились"
	if len(changed) > 0 {
		details = "изменено: " + strings.Join(changed, "; ")
	}
	s.adminLogAction(r.Context(), actor, "rights", "", details, s.clientIP(r))
	s.notifyStaff("viewadminban", "RIGHTS: "+actor.Nick+" изменил уровни прав: "+details)
	s.redirectWithFlash(w, r, "/admin/rights", "ok", "Уровни прав сохранены.")
}
