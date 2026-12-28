package server

import (
	"context"
	"crypto/subtle"
	"fmt"
	"net/http"
	"strings"
	"time"

	"chat.php.spb/internal/auth"
	"chat.php.spb/internal/store"
)

const (
	sessionTTL  = 24 * time.Hour
	rememberTTL = 30 * 24 * time.Hour
)

// reqSession is the session attached to a request.
type reqSession struct {
	Sess  *store.Session
	Token string
}

func currentSession(r *http.Request) *reqSession {
	rs, _ := r.Context().Value(sessionContextKey).(*reqSession)
	return rs
}

func sessionFromContext(ctx context.Context) *reqSession {
	rs, _ := ctx.Value(sessionContextKey).(*reqSession)
	return rs
}

func (s *Server) ttl(sess *store.Session) time.Duration {
	if sess.Remember {
		return rememberTTL
	}
	return sessionTTL
}

// newAnonymousSession creates and stores a fresh session and CSRF token.
func (s *Server) newAnonymousSession(r *http.Request) (*reqSession, error) {
	token, hash, err := auth.NewSessionToken()
	if err != nil {
		return nil, err
	}
	csrf, err := auth.RandomToken(24)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	sess := &store.Session{
		ID:         hash,
		CreatedAt:  now.Unix(),
		LastSeenAt: now.Unix(),
		ExpiresAt:  now.Add(sessionTTL).Unix(),
		IP:         s.clientIP(r),
		UserAgent:  truncate(r.UserAgent(), 300),
		DataJSON:   "{}",
		CSRF:       csrf,
	}
	if err := s.st.CreateSession(r.Context(), sess); err != nil {
		return nil, err
	}
	return &reqSession{Sess: sess, Token: token}, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

func (s *Server) setSessionCookie(w http.ResponseWriter, rs *reqSession) {
	c := &http.Cookie{
		Name:     s.cfg.CookieName,
		Value:    rs.Token,
		Path:     "/",
		HttpOnly: true,
		Secure:   s.cfg.SecureCookies(),
		SameSite: http.SameSiteLaxMode,
	}
	if rs.Sess.Remember {
		c.MaxAge = int(rememberTTL.Seconds())
		c.Expires = time.Now().Add(rememberTTL)
	}
	http.SetCookie(w, c)
}

// withSession loads the session cookie or creates a fresh anonymous session.
// It also slides the session expiry forward.
func (s *Server) withSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var rs *reqSession
		if c, err := r.Cookie(s.cfg.CookieName); err == nil && c.Value != "" {
			sess, err := s.st.GetSession(r.Context(), auth.HashToken(c.Value))
			if err == nil && sess.ExpiresAt > time.Now().Unix() {
				rs = &reqSession{Sess: sess, Token: c.Value}
			}
		}
		if rs == nil {
			var err error
			rs, err = s.newAnonymousSession(r)
			if err != nil {
				s.log.Error("create session", "err", err)
				http.Error(w, "internal server error", http.StatusInternalServerError)
				return
			}
			s.setSessionCookie(w, rs)
		} else {
			now := time.Now()
			ttl := s.ttl(rs.Sess)
			if now.Unix()-rs.Sess.LastSeenAt > 60 || rs.Sess.ExpiresAt-now.Unix() < int64(ttl.Seconds())-60 {
				newExpiry := now.Add(ttl).Unix()
				if err := s.st.UpdateSessionActivity(r.Context(), rs.Sess.ID, now.Unix(), newExpiry); err != nil {
					s.log.Warn("touch session", "err", err)
				} else {
					rs.Sess.LastSeenAt = now.Unix()
					rs.Sess.ExpiresAt = newExpiry
				}
				if rs.Sess.Remember {
					s.setSessionCookie(w, rs)
				}
			}
		}
		ctx := context.WithValue(r.Context(), sessionContextKey, rs)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// rotateSession invalidates the current session and creates a new one. It is
// used after privilege changes (login, registration, logout).
func (s *Server) rotateSession(w http.ResponseWriter, r *http.Request, mutate func(*store.Session)) (*reqSession, error) {
	if old := currentSession(r); old != nil {
		_ = s.st.DeleteSession(r.Context(), old.Sess.ID)
	}
	rs, err := s.newAnonymousSession(r)
	if err != nil {
		return nil, err
	}
	if mutate != nil {
		mutate(rs.Sess)
	}
	if err := s.st.UpdateSession(r.Context(), rs.Sess); err != nil {
		return nil, err
	}
	s.setSessionCookie(w, rs)
	// Put the new session into the request context so the current handler
	// sees it as well.
	*r = *r.WithContext(context.WithValue(r.Context(), sessionContextKey, rs))
	return rs, nil
}

// withCSRF validates the CSRF token for unsafe HTTP methods. The token can be
// sent as the `csrf` form field or as the X-CSRF-Token header.
func (s *Server) withCSRF(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			next.ServeHTTP(w, r)
			return
		}
		rs := currentSession(r)
		if rs == nil {
			http.Error(w, "no session", http.StatusForbidden)
			return
		}
		token := r.Header.Get("X-CSRF-Token")
		if token == "" {
			if strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "multipart/form-data") {
				r.Body = http.MaxBytesReader(w, r.Body, s.multipartBodyLimit())
				if err := r.ParseMultipartForm(8 << 20); err != nil {
					if r.MultipartForm != nil {
						_ = r.MultipartForm.RemoveAll()
					}
					http.Error(w, "invalid multipart form", http.StatusBadRequest)
					return
				}
				if r.MultipartForm != nil {
					defer r.MultipartForm.RemoveAll()
				}
				token = r.FormValue("csrf")
			} else {
				_ = r.ParseForm()
				token = r.PostFormValue("csrf")
			}
		}
		if token == "" || subtle.ConstantTimeCompare([]byte(token), []byte(rs.Sess.CSRF)) != 1 {
			if r.MultipartForm != nil {
				_ = r.MultipartForm.RemoveAll()
			}
			http.Error(w, "invalid csrf token", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// redirect writes a 303 See Other response.
func redirect(w http.ResponseWriter, r *http.Request, to string) {
	http.Redirect(w, r, to, http.StatusSeeOther)
}

func badRequest(w http.ResponseWriter, msg string) {
	http.Error(w, msg, http.StatusBadRequest)
}

func (s *Server) sessionError(w http.ResponseWriter, err error) {
	s.log.Error("session", "err", err)
	http.Error(w, "internal server error", http.StatusInternalServerError)
}

var _ = fmt.Sprintf
