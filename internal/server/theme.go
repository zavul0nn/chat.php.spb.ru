package server

import (
	"encoding/json"
	"net/http"
	"strings"

	"chat.php.spb/internal/domain"
)

const (
	themeCookieName = "chatphpspb_theme"
	themeCookieAge  = 365 * 24 * 60 * 60
)

func (s *Server) themeCookie(r *http.Request) string {
	c, err := r.Cookie(themeCookieName)
	if err != nil || !domain.IsAllowedTheme(c.Value) {
		return ""
	}
	return c.Value
}

func (s *Server) setThemeCookie(w http.ResponseWriter, theme string) {
	if !domain.IsAllowedTheme(theme) {
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: themeCookieName, Value: theme, Path: "/", MaxAge: themeCookieAge,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: s.cfg.SecureCookies(),
	})
}

func (s *Server) clearThemeCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: themeCookieName, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: s.cfg.SecureCookies(),
	})
}

// applyThemeCookieToUser transfers an anonymous main-page theme choice into
// the account that is about to sign in.
func (s *Server) applyThemeCookieToUser(r *http.Request, userID int64, settingsJSON *string) {
	theme := s.themeCookie(r)
	if theme == "" {
		return
	}
	cfg := s.set.Get()
	us := domain.LoadUserSettings(*settingsJSON, cfg)
	if us.Theme == theme {
		return
	}
	us.Theme = theme
	encoded := us.JSON()
	if err := s.st.UpdateUserSettingsJSON(r.Context(), userID, encoded); err != nil {
		s.log.Warn("save login theme", "user", userID, "err", err)
		return
	}
	*settingsJSON = encoded
}

func (s *Server) handleTheme(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		s.redirectWithFlash(w, r, "/", "error", "Некорректная форма.")
		return
	}
	theme := strings.TrimSpace(r.PostFormValue("theme"))
	if !domain.IsAllowedTheme(theme) {
		s.redirectWithFlash(w, r, "/", "error", "Неизвестная тема.")
		return
	}
	if user := currentUser(r); user != nil {
		cfg := s.set.Get()
		us := domain.LoadUserSettings(user.SettingsJSON, cfg)
		us.Theme = theme
		if err := s.st.UpdateUserSettingsJSON(r.Context(), user.ID, us.JSON()); err != nil {
			s.log.Error("save main theme", "user", user.ID, "err", err)
			s.redirectWithFlash(w, r, "/", "error", "Не удалось сохранить тему.")
			return
		}
		s.hub.RefreshUser(r.Context(), user.ID)
		s.clearThemeCookie(w)
		redirect(w, r, "/")
		return
	}
	s.setThemeCookie(w, theme)
	if rs := currentSession(r); rs != nil {
		var gd domain.GuestSessionData
		if strings.TrimSpace(rs.Sess.DataJSON) != "" {
			_ = json.Unmarshal([]byte(rs.Sess.DataJSON), &gd)
		}
		if gd.Settings == nil {
			settings := domain.DefaultUserSettings(s.set.Get())
			gd.Settings = &settings
		}
		gd.Settings.Theme = theme
		if data, err := json.Marshal(gd); err == nil {
			if err := s.st.UpdateSessionData(r.Context(), rs.Sess.ID, string(data)); err != nil {
				s.log.Warn("save guest theme", "err", err)
			}
		}
	}
	redirect(w, r, "/")
}
