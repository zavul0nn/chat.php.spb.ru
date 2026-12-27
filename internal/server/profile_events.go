package server

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"chat.php.spb/internal/domain"
	"chat.php.spb/internal/settings"
)

type profileEventDef struct {
	Key         string
	Label       string
	Description string
}

var profileEventDefs = []profileEventDef{
	{"mention_first", "Первое упоминание меня", "Кто-то впервые пишет в общий чат с вашим ником."},
	{"mention_repeat", "Повторное упоминание", "Следующие сообщения того же автора с вашим ником."},
	{"private_first", "Первое личное сообщение", "Первый приват от этого автора."},
	{"private_repeat", "Повторное личное сообщение", "Следующие приваты от этого автора."},
	{"join", "Вход пользователя", "Кто-то входит в чат."},
	{"notice", "Служебные сообщения", "Системные уведомления и ответы сервера."},
}

type profileEventRow struct {
	Key             string
	Label           string
	Description     string
	Notify          string
	Sound           string
	Save            string
	Cooldown        string
	DefaultNotify   bool
	DefaultSound    bool
	DefaultSave     bool
	DefaultCooldown int
	DefaultSummary  string
}

func eventPrefByKey(ev settings.EventSettings, key string) settings.EventPref {
	switch key {
	case "mention_first":
		return ev.MentionFirst
	case "mention_repeat":
		return ev.MentionRepeat
	case "private_first":
		return ev.PrivateFirst
	case "private_repeat":
		return ev.PrivateRepeat
	case "join":
		return ev.Join
	case "notice":
		return ev.Notice
	default:
		return settings.EventPref{}
	}
}

func triStateString(p *bool) string {
	if p == nil {
		return ""
	}
	if *p {
		return "1"
	}
	return "0"
}

func boolWord(v bool) string {
	if v {
		return "вкл"
	}
	return "выкл"
}

func buildProfileEventRows(us domain.UserSettings, cfg *settings.Settings) []profileEventRow {
	rows := make([]profileEventRow, 0, len(profileEventDefs))
	for _, def := range profileEventDefs {
		pref := eventPrefByKey(cfg.Events, def.Key)
		var ov domain.EventOverride
		if us.Events != nil {
			ov = us.Events[def.Key]
		}
		row := profileEventRow{
			Key: def.Key, Label: def.Label, Description: def.Description,
			Notify: triStateString(ov.Notify), Sound: triStateString(ov.Sound),
			Save:          triStateString(ov.Save),
			DefaultNotify: pref.Notify, DefaultSound: pref.Sound,
			DefaultSave: pref.Save, DefaultCooldown: pref.CooldownSeconds,
			DefaultSummary: fmt.Sprintf("уведомления %s, звук %s, история %s, пауза %d с",
				boolWord(pref.Notify), boolWord(pref.Sound), boolWord(pref.Save), pref.CooldownSeconds),
		}
		if ov.CooldownSeconds != nil {
			row.Cooldown = strconv.Itoa(*ov.CooldownSeconds)
		}
		rows = append(rows, row)
	}
	return rows
}

func parseEventTriState(raw string) (*bool, error) {
	switch strings.TrimSpace(raw) {
	case "":
		return nil, nil
	case "1":
		v := true
		return &v, nil
	case "0":
		v := false
		return &v, nil
	default:
		return nil, errors.New("недопустимое значение")
	}
}

func parseEventOverride(r *http.Request, key string) (domain.EventOverride, error) {
	var ov domain.EventOverride
	var err error
	if ov.Notify, err = parseEventTriState(r.PostFormValue("event_" + key + "_notify")); err != nil {
		return ov, errors.New("недопустимое значение уведомлений")
	}
	if ov.Sound, err = parseEventTriState(r.PostFormValue("event_" + key + "_sound")); err != nil {
		return ov, errors.New("недопустимое значение звука")
	}
	if ov.Save, err = parseEventTriState(r.PostFormValue("event_" + key + "_save")); err != nil {
		return ov, errors.New("недопустимое значение истории")
	}
	if raw := strings.TrimSpace(r.PostFormValue("event_" + key + "_cooldown")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 || n > 86400 {
			return ov, errors.New("пауза должна быть числом от 0 до 86400 секунд")
		}
		ov.CooldownSeconds = &n
	}
	return ov, nil
}

func applyUserEventsForm(r *http.Request, us *domain.UserSettings) error {
	_ = r.ParseForm()
	events := us.Events
	if events == nil {
		events = map[string]domain.EventOverride{}
	}
	for _, def := range profileEventDefs {
		ov, err := parseEventOverride(r, def.Key)
		if err != nil {
			return fmt.Errorf("событие «%s»: %s", def.Label, err.Error())
		}
		if ov.Notify == nil && ov.Sound == nil && ov.Save == nil && ov.CooldownSeconds == nil {
			delete(events, def.Key)
		} else {
			events[def.Key] = ov
		}
	}
	if len(events) == 0 {
		us.Events = nil
	} else {
		us.Events = events
	}
	return nil
}

func (s *Server) handleProfileEventsPost(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		s.redirectWithFlash(w, r, "/", "error", "Войдите.")
		return
	}
	cfg := s.set.Get()
	us := domain.LoadUserSettings(user.SettingsJSON, cfg)
	if err := applyUserEventsForm(r, &us); err != nil {
		s.redirectWithFlash(w, r, "/profile#events", "error", err.Error()+".")
		return
	}
	domain.SanitizeUserSettings(&us, s.userAccess(user), cfg)
	if err := s.st.UpdateUserSettingsJSON(r.Context(), user.ID, us.JSON()); err != nil {
		s.log.Error("save event settings", "err", err)
		s.redirectWithFlash(w, r, "/profile#events", "error", "Не удалось сохранить настройки событий.")
		return
	}
	s.hub.RefreshUser(r.Context(), user.ID)
	s.redirectWithFlash(w, r, "/profile#events", "ok", "Настройки событий сохранены.")
}
