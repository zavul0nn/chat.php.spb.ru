package server

import (
	"net/http"
	"strings"

	"chat.php.spb/internal/store"
)

type adminLogRow struct {
	store.AdminLogEntry
	ActionLabel string
}

var adminActionLabels = map[string]string{
	"autoban":       "Автобан",
	"addban":        "Добавление бана",
	"delban":        "Снятие бана",
	"useredit":      "Редактирование анкеты",
	"usersetup":     "Изменение персональных настроек",
	"usergood":      "Изменение статуса good",
	"usernewpass":   "Смена пароля",
	"userdelete":    "Удаление пользователя",
	"admin_promote": "Назначение администратора",
	"admin_edit":    "Изменение администратора",
	"admin_block":   "Блокировка администратора",
	"admin_unblock": "Разблокировка администратора",
	"rights":        "Изменение уровней прав",
	"topic":         "Смена топика",
	"clear_history": "Очистка буфера сообщений",
	"pingall":       "/pingall",
	"settings":      "Изменение настроек",
	"delstat":       "Очистка статистики",
	"room_create":   "Создание комнаты",
	"room_update":   "Изменение комнаты",
	"room_delete":   "Удаление комнаты",
}

func adminActionLabel(action string) string {
	if label, ok := adminActionLabels[action]; ok {
		return label
	}
	if action == "" {
		return "—"
	}
	return action
}

func (s *Server) handleAdminLogGet(w http.ResponseWriter, r *http.Request) {
	_, _, ok := s.requireRight(w, r, "adminview")
	if !ok {
		return
	}
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	page := parseAdminPage(r)
	offset := (page - 1) * adminPageSize
	entries, total, err := s.st.ListAdminLog(r.Context(), query, offset, adminPageSize)
	if err != nil {
		s.log.Warn("list admin log", "err", err)
		s.renderMessage(w, r, http.StatusInternalServerError, "Ошибка", "Не удалось загрузить журнал.")
		return
	}
	pages := adminPageCount(total, adminPageSize)
	if total > 0 && page > pages {
		page = pages
		offset = (page - 1) * adminPageSize
		entries, total, err = s.st.ListAdminLog(r.Context(), query, offset, adminPageSize)
		if err != nil {
			s.log.Warn("list admin log", "err", err)
			s.renderMessage(w, r, http.StatusInternalServerError, "Ошибка", "Не удалось загрузить журнал.")
			return
		}
	}
	rows := make([]adminLogRow, 0, len(entries))
	for i := range entries {
		rows = append(rows, adminLogRow{
			AdminLogEntry: entries[i],
			ActionLabel:   adminActionLabel(entries[i].Action),
		})
	}
	s.render(w, r, http.StatusOK, "admin_log", map[string]any{
		"Title":    "Журнал действий",
		"AdminTab": "log",
		"Entries":  rows,
		"Total":    total,
		"Query":    query,
		"Pager":    newAdminPager("/admin/log", query, page, adminPageSize, total),
	})
}
