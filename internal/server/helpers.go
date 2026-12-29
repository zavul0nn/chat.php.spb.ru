package server

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"html/template"
	"net/http"
	"strings"
	"time"

	"chat.php.spb/internal/domain"
	"chat.php.spb/internal/store"
)

const flashCookieName = "chat.php.spb_flash"

func (s *Server) withUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rs := currentSession(r)
		if rs != nil && rs.Sess.Auth && rs.Sess.UserID != nil {
			user, err := s.st.GetUserByID(r.Context(), *rs.Sess.UserID)
			if err == nil {
				r = r.WithContext(context.WithValue(r.Context(), userContextKey, user))
			} else if errors.Is(err, store.ErrNotFound) {
				rs.Sess.Auth = false
				rs.Sess.UserID = nil
				rs.Sess.Nick = ""
				_ = s.st.UpdateSession(r.Context(), rs.Sess)
			} else {
				s.log.Warn("load user", "err", err)
			}
		} else if rs != nil && rs.Sess.Auth && rs.Sess.UserID == nil {
			rs.Sess.Auth = false
			_ = s.st.UpdateSession(r.Context(), rs.Sess)
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) isOwner(u *store.User) bool {
	return u != nil && s.ownerNick != "" && strings.EqualFold(u.Nick, s.ownerNick)
}

func (s *Server) userAccess(u *store.User) int {
	if u == nil {
		return 0
	}
	if s.isOwner(u) {
		return 1000
	}
	if u.AdminBlocked {
		return 0
	}
	return u.Access
}

func (s *Server) themeFor(r *http.Request) string {
	cfg := s.set.Get()
	if u := currentUser(r); u != nil {
		us := domain.LoadUserSettings(u.SettingsJSON, cfg)
		return domain.NormalizeTheme(us.Theme, cfg.DefaultTheme)
	}
	if theme := s.themeCookie(r); theme != "" {
		return theme
	}
	if rs := currentSession(r); rs != nil && rs.Sess.DataJSON != "" {
		var gd domain.GuestSessionData
		if err := json.Unmarshal([]byte(rs.Sess.DataJSON), &gd); err == nil && gd.Settings != nil {
			return domain.NormalizeTheme(gd.Settings.Theme, cfg.DefaultTheme)
		}
	}
	return domain.NormalizeTheme("", cfg.DefaultTheme)
}

func (s *Server) setFlash(w http.ResponseWriter, kind, msg string) {
	if len(msg) > 3000 {
		msg = msg[:3000]
	}
	b := base64.RawURLEncoding.EncodeToString([]byte(kind + "|" + msg))
	http.SetCookie(w, &http.Cookie{
		Name: flashCookieName, Value: b, Path: "/", MaxAge: 120,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: s.cfg.SecureCookies(),
	})
}

func (s *Server) takeFlash(w http.ResponseWriter, r *http.Request) (string, string) {
	c, err := r.Cookie(flashCookieName)
	if err != nil {
		return "", ""
	}
	http.SetCookie(w, &http.Cookie{
		Name: flashCookieName, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: s.cfg.SecureCookies(),
	})
	b, err := base64.RawURLEncoding.DecodeString(c.Value)
	if err != nil {
		return "", ""
	}
	parts := strings.SplitN(string(b), "|", 2)
	if len(parts) != 2 {
		return "", ""
	}
	return parts[0], parts[1]
}

func (s *Server) pageData(w http.ResponseWriter, r *http.Request) map[string]any {
	cfg := s.set.Get()
	user := currentUser(r)
	access := s.userAccess(user)
	rs := currentSession(r)
	nick := ""
	if user != nil {
		nick = user.Nick
	} else if rs != nil && !rs.Sess.Auth {
		nick = rs.Sess.Nick
	}
	flashKind, flashText := s.takeFlash(w, r)
	csrf := ""
	if rs != nil {
		csrf = rs.Sess.CSRF
	}
	canRegister := domain.CanRegister(cfg.NewRegistrationMode, user != nil, access)
	brandLeft, brandRight := splitBrand(cfg.Title)
	data := map[string]any{
		"SiteTitle":   cfg.Title,
		"Title":       cfg.Title,
		"CSRF":        csrf,
		"Path":        r.URL.Path,
		"User":        user,
		"Nick":        nick,
		"Access":      access,
		"Rights":      cfg.Rights,
		"Theme":       s.themeFor(r),
		"Themes":      domain.AllowedThemes,
		"FlashKind":   flashKind,
		"FlashText":   flashText,
		"OnlineCount": len(s.hub.OnlineNicks()),
		"CanRegister": canRegister,
		"IsOwner":     s.isOwner(user),
		"Year":        time.Now().Year(),
		"BrandLeft":   brandLeft,
		"BrandRight":  brandRight,
		"HideNav":     false,
	}
	return data
}

func splitBrand(title string) (string, string) {
	title = strings.TrimSpace(title)
	if i := strings.Index(title, "."); i >= 0 && i < len(title)-1 {
		return title[:i+1], title[i+1:]
	}
	return title, ""
}

func (s *Server) render(w http.ResponseWriter, r *http.Request, status int, name string, data map[string]any) {
	t, ok := s.tmpl[name]
	if !ok {
		s.log.Error("template not found", "name", name)
		http.Error(w, "template not found", http.StatusInternalServerError)
		return
	}
	d := s.pageData(w, r)
	for k, v := range data {
		d[k] = v
	}
	if _, ok := d["Page"]; !ok {
		d["Page"] = name
	}
	var buf bytes.Buffer
	var err error
	if name == "chat" {
		err = t.ExecuteTemplate(&buf, "chat", d)
	} else {
		err = t.ExecuteTemplate(&buf, "layout", d)
	}
	if err != nil {
		s.log.Error("render template", "name", name, "err", err)
		http.Error(w, "template render error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}

func (s *Server) renderMessage(w http.ResponseWriter, r *http.Request, status int, title, text string) {
	s.render(w, r, status, "message", map[string]any{
		"Title":   title,
		"Message": text,
	})
}

// rawHTML marks server-sanitized HTML as safe for html/template.
func rawHTML(s string) template.HTML { return template.HTML(s) }

func (s *Server) redirectWithFlash(w http.ResponseWriter, r *http.Request, to, kind, msg string) {
	s.setFlash(w, kind, msg)
	redirect(w, r, to)
}
