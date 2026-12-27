package server

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"chat.php.spb/internal/auth"
	"chat.php.spb/internal/domain"
	"chat.php.spb/internal/store"
)

const passwordResetTTL = time.Hour

func (s *Server) handleForgotGet(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusOK, "forgot", map[string]any{
		"Title":          "Восстановление пароля",
		"SMTPConfigured": s.smtpConfigured(),
		"HideNav":        true,
	})
}

func (s *Server) handleForgotPost(w http.ResponseWriter, r *http.Request) {
	if !s.smtpConfigured() {
		s.redirectWithFlash(w, r, "/forgot", "error", "Восстановление пароля по e-mail не настроено. Обратитесь к администратору.")
		return
	}
	_ = r.ParseForm()
	email := strings.TrimSpace(r.PostFormValue("email"))
	if !domain.ValidEmail(email) {
		s.redirectWithFlash(w, r, "/forgot", "error", "Введите корректный e-mail.")
		return
	}
	ip := s.clientIP(r)
	limitKey := "forgot:" + ip
	if ok, _ := s.limiter.allowed(limitKey, 5, 15*time.Minute); !ok {
		s.redirectWithFlash(w, r, "/forgot", "error", "Слишком много запросов. Попробуйте немного позже.")
		return
	}
	s.limiter.failed(limitKey, 5, 15*time.Minute, 15*time.Minute)

	// Always answer the same way, whether the e-mail exists or not.
	user, err := s.st.FindUserByEmail(r.Context(), email)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		s.log.Warn("find user by email", "err", err)
	}
	if err == nil && user != nil {
		profile := domain.LoadProfile(user.ProfileJSON)
		if profile.AllowPasswordRecovery && strings.TrimSpace(user.Email) != "" {
			token, terr := auth.RandomToken(32)
			if terr != nil {
				s.log.Error("generate password reset token", "err", terr)
			} else {
				now := time.Now()
				_ = s.st.DeletePasswordResetsForUser(r.Context(), user.ID)
				rec := &store.PasswordReset{
					TokenHash: auth.HashToken(token), UserID: user.ID,
					CreatedAt: now.Unix(), ExpiresAt: now.Add(passwordResetTTL).Unix(), IP: ip,
				}
				if err := s.st.CreatePasswordReset(r.Context(), rec); err != nil {
					s.log.Warn("create password reset", "err", err)
				} else {
					link := strings.TrimRight(s.cfg.PublicURL, "/") + "/reset?token=" + url.QueryEscape(token)
					body := fmt.Sprintf(
						"Здравствуйте, %s!\r\n\r\n"+
							"Вы запросили восстановление пароля на чате %s.\r\n"+
							"Перейдите по ссылке, чтобы задать новый пароль:\r\n\r\n%s\r\n\r\n"+
							"Ссылка действительна один час. Если вы не запрашивали восстановление, проигнорируйте это письмо.\r\n",
						user.Nick, s.cfg.PublicURL, link)
					if err := s.sendMail(user.Email, "Восстановление пароля", body); err != nil {
						s.log.Warn("send password reset email", "err", err)
					}
				}
			}
		}
	}
	s.redirectWithFlash(w, r, "/forgot", "ok",
		"Если такой e-mail зарегистрирован и восстановление разрешено, мы отправили письмо со ссылкой.")
}

func (s *Server) handleResetGet(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimSpace(r.URL.Query().Get("token"))
	invalid := token == ""
	if !invalid {
		rec, err := s.st.GetPasswordReset(r.Context(), auth.HashToken(token))
		if err != nil || rec.UsedAt != 0 || rec.ExpiresAt <= time.Now().Unix() {
			invalid = true
		}
	}
	if invalid {
		s.render(w, r, http.StatusBadRequest, "reset", map[string]any{
			"Title": "Новый пароль", "Invalid": true, "HideNav": true,
		})
		return
	}
	cfg := s.set.Get()
	s.render(w, r, http.StatusOK, "reset", map[string]any{
		"Title": "Новый пароль", "Token": token,
		"PasswordMin": cfg.PasswordMinLength, "HideNav": true,
	})
}

func (s *Server) handleResetPost(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	token := strings.TrimSpace(r.PostFormValue("token"))
	pass := r.PostFormValue("password")
	pass2 := r.PostFormValue("password2")
	cfg := s.set.Get()
	if token == "" {
		s.redirectWithFlash(w, r, "/forgot", "error", "Ссылка недействительна или истекла.")
		return
	}
	if runeLen(pass) < cfg.PasswordMinLength {
		s.redirectWithFlash(w, r, "/forgot", "error",
			fmt.Sprintf("Пароль должен быть не короче %d символов.", cfg.PasswordMinLength))
		return
	}
	if runeLen(pass) > 128 {
		s.redirectWithFlash(w, r, "/forgot", "error", "Пароль слишком длинный.")
		return
	}
	if pass != pass2 {
		s.redirectWithFlash(w, r, "/forgot", "error", "Пароли не совпадают.")
		return
	}
	hash, err := auth.HashPassword(pass)
	if err != nil {
		s.log.Error("hash reset password", "err", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	uid, ok, err := s.st.ConsumePasswordReset(r.Context(), auth.HashToken(token), time.Now().Unix())
	if err != nil {
		s.log.Error("consume password reset", "err", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	if !ok {
		s.redirectWithFlash(w, r, "/forgot", "error", "Ссылка недействительна или истекла.")
		return
	}
	if err := s.st.UpdateUserPassword(r.Context(), uid, hash); err != nil {
		s.log.Error("update reset password", "err", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	_, _ = s.st.DeleteOtherSessions(r.Context(), uid, "")
	_ = s.st.DeletePasswordResetsForUser(r.Context(), uid)
	s.hub.KickUser(uid, "Смена пароля", "Пароль изменён. Войдите заново.", "/")
	s.redirectWithFlash(w, r, "/", "ok", "Пароль изменён. Войдите с новым паролем.")
}
