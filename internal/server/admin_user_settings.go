package server

import (
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"chat.php.spb/internal/domain"
	"chat.php.spb/internal/store"
)

func adminUserSettingsURL(id int64) string {
	return adminUserURL(id) + "/settings"
}

// adminUserSettingsTarget enforces the usersetup/useredit rights and the
// usual target-level restrictions for editing another user's settings.
func (s *Server) adminUserSettingsTarget(w http.ResponseWriter, r *http.Request) (*store.User, *store.User, int, bool) {
	actor, access, ok := s.requireRight(w, r, "usersetup")
	if !ok {
		return nil, nil, 0, false
	}
	cfg := s.set.Get()
	if access < cfg.AccessLevel("useredit") {
		s.renderMessage(w, r, http.StatusForbidden, "Доступ запрещён", "Недостаточно прав для изменения пользователей.")
		return nil, nil, 0, false
	}
	target, ok := s.adminUserFromPath(w, r)
	if !ok {
		return nil, nil, 0, false
	}
	if !s.requireManageUser(w, r, actor, access, target) {
		return nil, nil, 0, false
	}
	return actor, target, access, true
}

func (s *Server) handleAdminUserSettingsGet(w http.ResponseWriter, r *http.Request) {
	_, target, _, ok := s.adminUserSettingsTarget(w, r)
	if !ok {
		return
	}
	cfg := s.set.Get()
	us := domain.LoadUserSettings(target.SettingsJSON, cfg)
	domain.SanitizeUserSettings(&us, 1000, cfg)
	if us.StatusIndex < 0 || us.StatusIndex >= len(cfg.Statuses) {
		us.StatusIndex = 0
	}
	ignores, err := s.st.ListIgnores(r.Context(), target.ID)
	if err != nil {
		s.log.Warn("list user ignores", "user", target.ID, "err", err)
	}
	s.render(w, r, http.StatusOK, "admin_user_settings", map[string]any{
		"Title":     "Настройки: " + target.Nick,
		"AdminTab":  "users",
		"Target":    target,
		"UserURL":   adminUserURL(target.ID),
		"Settings":  us,
		"EventRows": buildProfileEventRows(us, cfg),
		"Ignores":   ignores,
		"Statuses":  cfg.Statuses,
		"Themes":    domain.AllowedThemes,
		"Fonts":     domain.AllowedFonts,
		"Colors":    domain.AllowedColors,
		"NickBGs":   domain.AllowedNickBackgrounds,
		"TextBGs":   domain.AllowedTextBackgrounds,
	})
}

func (s *Server) handleAdminUserSettingsPost(w http.ResponseWriter, r *http.Request) {
	actor, target, access, ok := s.adminUserSettingsTarget(w, r)
	if !ok {
		return
	}
	cfg := s.set.Get()
	us := domain.LoadUserSettings(target.SettingsJSON, cfg)
	applyUserSettingsForm(r, &us, cfg)
	domain.SanitizeUserSettings(&us, access, cfg)
	if err := s.st.UpdateUserSettingsJSON(r.Context(), target.ID, us.JSON()); err != nil {
		s.log.Error("save admin user settings", "user", target.ID, "err", err)
		s.redirectWithFlash(w, r, adminUserSettingsURL(target.ID), "error", "Не удалось сохранить настройки пользователя.")
		return
	}
	s.hub.RefreshUser(r.Context(), target.ID)
	s.adminLogAction(r.Context(), actor, "usersetup", target.Nick,
		"изменены персональные настройки", s.clientIP(r))
	s.redirectWithFlash(w, r, adminUserSettingsURL(target.ID), "ok", "Настройки пользователя сохранены.")
}

func (s *Server) handleAdminUserEventsPost(w http.ResponseWriter, r *http.Request) {
	actor, target, access, ok := s.adminUserSettingsTarget(w, r)
	if !ok {
		return
	}
	cfg := s.set.Get()
	us := domain.LoadUserSettings(target.SettingsJSON, cfg)
	if err := applyUserEventsForm(r, &us); err != nil {
		s.redirectWithFlash(w, r, adminUserSettingsURL(target.ID)+"#events", "error", err.Error()+".")
		return
	}
	domain.SanitizeUserSettings(&us, access, cfg)
	if err := s.st.UpdateUserSettingsJSON(r.Context(), target.ID, us.JSON()); err != nil {
		s.log.Error("save admin user events", "user", target.ID, "err", err)
		s.redirectWithFlash(w, r, adminUserSettingsURL(target.ID)+"#events", "error", "Не удалось сохранить настройки событий.")
		return
	}
	s.hub.RefreshUser(r.Context(), target.ID)
	s.adminLogAction(r.Context(), actor, "usersetup", target.Nick,
		"изменены настройки событий", s.clientIP(r))
	s.redirectWithFlash(w, r, adminUserSettingsURL(target.ID)+"#events", "ok", "Настройки событий сохранены.")
}

func (s *Server) handleAdminUserIgnoreAddPost(w http.ResponseWriter, r *http.Request) {
	actor, target, _, ok := s.adminUserSettingsTarget(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	nick := strings.TrimSpace(r.PostFormValue("nick"))
	if nick == "" || utf8.RuneCountInString(nick) > 100 {
		s.redirectWithFlash(w, r, adminUserSettingsURL(target.ID)+"#ignores", "error",
			"Укажите ник для игнора (до 100 символов).")
		return
	}
	cfg := s.set.Get()
	if cfg.IgnoreMax > 0 {
		count, err := s.st.CountIgnores(r.Context(), target.ID)
		if err != nil {
			s.log.Warn("count user ignores", "user", target.ID, "err", err)
		} else if count >= cfg.IgnoreMax {
			s.redirectWithFlash(w, r, adminUserSettingsURL(target.ID)+"#ignores", "error",
				"Достигнут лимит игноров пользователя.")
			return
		}
	}
	if err := s.st.AddIgnore(r.Context(), target.ID, nick, time.Now().Unix()); err != nil {
		s.log.Error("admin add ignore", "user", target.ID, "err", err)
		s.redirectWithFlash(w, r, adminUserSettingsURL(target.ID)+"#ignores", "error", "Не удалось добавить игнор.")
		return
	}
	s.hub.RefreshUser(r.Context(), target.ID)
	s.adminLogAction(r.Context(), actor, "usersetup", target.Nick, "добавлен игнор: "+nick, s.clientIP(r))
	s.redirectWithFlash(w, r, adminUserSettingsURL(target.ID)+"#ignores", "ok", "Игнор добавлен.")
}

func (s *Server) handleAdminUserIgnoreRemovePost(w http.ResponseWriter, r *http.Request) {
	actor, target, _, ok := s.adminUserSettingsTarget(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	nick := strings.TrimSpace(r.PostFormValue("nick"))
	if nick == "" {
		s.redirectWithFlash(w, r, adminUserSettingsURL(target.ID)+"#ignores", "error", "Ник не указан.")
		return
	}
	if err := s.st.RemoveIgnore(r.Context(), target.ID, nick); err != nil {
		s.log.Error("admin remove ignore", "user", target.ID, "err", err)
		s.redirectWithFlash(w, r, adminUserSettingsURL(target.ID)+"#ignores", "error", "Не удалось снять игнор.")
		return
	}
	s.hub.RefreshUser(r.Context(), target.ID)
	s.adminLogAction(r.Context(), actor, "usersetup", target.Nick, "снят игнор: "+nick, s.clientIP(r))
	s.redirectWithFlash(w, r, adminUserSettingsURL(target.ID)+"#ignores", "ok", "Игнор снят.")
}
