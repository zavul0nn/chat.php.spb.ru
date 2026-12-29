package server

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"chat.php.spb/internal/auth"
	"chat.php.spb/internal/domain"
	"chat.php.spb/internal/store"
)

func (s *Server) showLogin(w http.ResponseWriter, r *http.Request, status int, errMsg, formNick string) {
	cfg := s.set.Get()
	rs := currentSession(r)
	user := currentUser(r)
	canGuest := user == nil && cfg.ShowGuestLogin &&
		domain.CanUseByMode(cfg.JoinMode, false, 0, 0)
	var topicHTML any
	if cfg.TopicIndex {
		roomName := cfg.DefaultRoom
		if roomName == "" {
			roomName = "main"
		}
		if room, err := s.st.GetRoom(r.Context(), roomName); err == nil && room.TopicHTML != "" {
			topicHTML = rawHTML(room.TopicHTML)
		}
	}
	talklog, err := s.talklogRows(r.Context(), talklogLimit)
	if err != nil {
		s.log.Warn("load talklog", "err", err)
	}
	formNick = strings.TrimSpace(formNick)
	if formNick == "" && rs != nil {
		formNick = rs.Sess.Nick
	}
	data := map[string]any{
		"Title":           cfg.Title,
		"Error":           errMsg,
		"FormNick":        formNick,
		"ShowGuestLogin":  canGuest,
		"OnlineNicks":     s.hub.OnlineNicks(),
		"TopicHTML":       topicHTML,
		"Talklog":         talklog,
		"PasswordLogin":   true,
		"ForgotAvailable": false,
		"HideNav":         true,
	}
	s.render(w, r, status, "login", data)
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	s.showLogin(w, r, http.StatusOK, "", "")
}

func (s *Server) loginKeys(r *http.Request, nick string) []string {
	ip := s.clientIP(r)
	keys := []string{"ip:" + ip}
	if nick != "" {
		keys = append(keys, "ipnick:"+ip+"|"+strings.ToLower(nick))
	}
	return keys
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	cfg := s.set.Get()
	if currentUser(r) != nil {
		redirect(w, r, "/chat")
		return
	}
	_ = r.ParseForm()
	nick := domain.NormalizeNickInput(r.PostFormValue("nick"))
	pass := r.PostFormValue("password")
	remember := r.PostFormValue("remember") != ""
	keys := s.loginKeys(r, nick)
	max := cfg.LoginMaxAttempts
	window := time.Duration(cfg.LoginWindowSeconds) * time.Second
	block := time.Duration(cfg.LoginBlockSeconds) * time.Second
	for _, k := range keys {
		if ok, wait := s.limiter.allowed(k, max, window); !ok {
			msg := "Слишком много попыток входа. Попробуйте позже."
			if wait > 0 {
				msg = fmt.Sprintf("Слишком много попыток входа. Попробуйте снова через %d мин.", int(wait.Minutes())+1)
			}
			s.showLogin(w, r, http.StatusTooManyRequests, msg, nick)
			return
		}
	}
	fail := func() {
		for _, k := range keys {
			s.limiter.failed(k, max, window, block)
		}
		s.showLogin(w, r, http.StatusUnauthorized, "Неверный ник или пароль.", nick)
	}
	if nick == "" || pass == "" {
		fail()
		return
	}
	user, err := s.st.GetUserByNick(r.Context(), nick)
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			s.log.Warn("login lookup", "err", err)
		}
		fail()
		return
	}
	ok, err := auth.VerifyPassword(pass, user.PasswordHash)
	if err != nil {
		s.log.Warn("password hash", "err", err)
		fail()
		return
	}
	if !ok {
		fail()
		return
	}
	if user.IsBanned {
		s.showLogin(w, r, http.StatusForbidden, "Аккаунт заблокирован: "+user.BanReason, nick)
		return
	}
	for _, k := range keys {
		s.limiter.reset(k)
	}
	if s.themeCookie(r) != "" {
		s.applyThemeCookieToUser(r, user.ID, &user.SettingsJSON)
		s.clearThemeCookie(w)
	}
	oldHash := ""
	if rs := currentSession(r); rs != nil {
		oldHash = rs.Sess.ID
	}
	uid := user.ID
	now := time.Now()
	_, err = s.rotateSession(w, r, func(sess *store.Session) {
		sess.Auth = true
		sess.UserID = &uid
		sess.Nick = user.Nick
		sess.Remember = remember
		sess.DataJSON = "{}"
		sess.LastSeenAt = now.Unix()
		ttl := sessionTTL
		if remember {
			ttl = rememberTTL
		}
		sess.ExpiresAt = now.Add(ttl).Unix()
	})
	if err != nil {
		s.log.Error("rotate session on login", "err", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	if oldHash != "" && oldHash != currentSession(r).Sess.ID {
		s.hub.DisconnectSession(oldHash, "Выполнен вход.", "/")
	}
	if err := s.st.UpdateUserLastLogin(r.Context(), user.ID, now.Unix()); err != nil {
		s.log.Warn("update last login", "err", err)
	}
	if err := s.st.UpdateUserLastIPHost(r.Context(), user.ID, s.clientIP(r), user.LastHost); err != nil {
		s.log.Warn("update last ip", "err", err)
	}
	redirect(w, r, "/chat")
}

func (s *Server) nickOnline(nick string) bool {
	key := domain.CanonicalNick(nick)
	for _, n := range s.hub.OnlineNicks() {
		if domain.CanonicalNick(n) == key {
			return true
		}
	}
	return false
}

func (s *Server) generateGuestNick(prefix string) string {
	prefix = strings.TrimSpace(prefix)
	if prefix == "" {
		prefix = "Гость"
	}
	if utf8.RuneCountInString(prefix) > 12 {
		prefix = string([]rune(prefix)[:12])
	}
	for i := 0; i < 200; i++ {
		n, err := rand.Int(rand.Reader, big.NewInt(10000))
		if err != nil {
			break
		}
		nick := fmt.Sprintf("%s%04d", prefix, n.Int64())
		if _, err := s.st.GetUserByNick(context.Background(), nick); err == nil {
			continue
		}
		if s.nickOnline(nick) {
			continue
		}
		return nick
	}
	return fmt.Sprintf("%s%04d", prefix, time.Now().UnixNano()%10000)
}

func (s *Server) handleGuestEnter(w http.ResponseWriter, r *http.Request) {
	cfg := s.set.Get()
	if currentUser(r) != nil {
		s.redirectWithFlash(w, r, "/chat", "info", "Вы уже авторизованы.")
		return
	}
	if !cfg.ShowGuestLogin || !domain.CanUseByMode(cfg.JoinMode, false, 0, 0) {
		s.redirectWithFlash(w, r, "/", "error", "Гостевой вход отключён.")
		return
	}
	_ = r.ParseForm()
	nick := domain.NormalizeNickInput(r.PostFormValue("guest_nick"))
	if nick == "" {
		nick = s.generateGuestNick(cfg.GuestNick)
	} else {
		if err := domain.ValidateNick(nick, cfg); err != nil {
			s.redirectWithFlash(w, r, "/", "error", err.Error())
			return
		}
		if _, err := s.st.GetUserByNick(r.Context(), nick); err == nil {
			s.redirectWithFlash(w, r, "/", "error", "Этот ник зарегистрирован. Войдите с паролем.")
			return
		}
		if s.nickOnline(nick) {
			s.redirectWithFlash(w, r, "/", "error", "Этот ник уже занят в чате.")
			return
		}
	}
	rs := currentSession(r)
	if rs == nil {
		http.Error(w, "no session", http.StatusInternalServerError)
		return
	}
	rs.Sess.Nick = nick
	rs.Sess.Auth = false
	rs.Sess.UserID = nil
	rs.Sess.LastSeenAt = time.Now().Unix()
	rs.Sess.ExpiresAt = time.Now().Add(sessionTTL).Unix()
	if err := s.st.UpdateSession(r.Context(), rs.Sess); err != nil {
		s.log.Error("save guest session", "err", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	redirect(w, r, "/chat")
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	rs := currentSession(r)
	if rs != nil {
		s.hub.DisconnectSession(rs.Sess.ID, "Вы вышли из аккаунта.", "/")
	}
	if _, err := s.rotateSession(w, r, nil); err != nil {
		s.log.Error("rotate session on logout", "err", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	s.redirectWithFlash(w, r, "/", "ok", "Вы вышли из аккаунта.")
}

func (s *Server) handleRegisterGet(w http.ResponseWriter, r *http.Request) {
	cfg := s.set.Get()
	user := currentUser(r)
	access := s.userAccess(user)
	if !domain.CanRegister(cfg.NewRegistrationMode, user != nil, access) {
		s.showLogin(w, r, http.StatusForbidden, "Регистрация новых пользователей сейчас закрыта.", "")
		return
	}
	s.showRegister(w, r, http.StatusOK, map[string]any{}, "")
}

// registerForm collects the default questionnaire fields.
type registerForm struct {
	Nick, Pass, Pass2, Email, Name, Location, ICQ, URL, Eye, Hair, Height, About string
	PublicEmail, BirthYear, Sex                                                  string
	AllowRecovery                                                                bool
}

func (f registerForm) asMap() map[string]any {
	return map[string]any{
		"nick": f.Nick, "email": f.Email, "name": f.Name, "location": f.Location,
		"icq": f.ICQ, "url": f.URL, "eye": f.Eye, "hair": f.Hair,
		"height": f.Height, "about": f.About, "public_email": f.PublicEmail,
		"birth_year": f.BirthYear, "sex": f.Sex, "allow_recovery": f.AllowRecovery,
	}
}

func (s *Server) showRegister(w http.ResponseWriter, r *http.Request, status int, form map[string]any, errMsg string) {
	cfg := s.set.Get()
	data := map[string]any{
		"Title":       "Регистрация",
		"Form":        form,
		"Error":       errMsg,
		"PasswordMin": cfg.PasswordMinLength,
		"YearNow":     time.Now().Year(),
		"HideNav":     true,
	}
	s.render(w, r, status, "register", data)
}

func parseBirthYear(s string) (int, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, true
	}
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, false
		}
		n = n*10 + int(r-'0')
		if n > 9999 {
			return 0, false
		}
	}
	now := time.Now().Year()
	if n < 1930 || n > now {
		return 0, false
	}
	return n, true
}

func parseSex(s string) int {
	switch strings.TrimSpace(s) {
	case "1":
		return 1
	case "2":
		return 2
	default:
		return 0
	}
}

func validURL(s string) bool {
	if s == "" {
		return true
	}
	if len(s) > 500 {
		return false
	}
	lower := strings.ToLower(s)
	if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		return false
	}
	return !strings.ContainsAny(s, " \t\r\n\"'<>")
}

func runeLen(s string) int { return utf8.RuneCountInString(s) }

func (s *Server) handleRegisterPost(w http.ResponseWriter, r *http.Request) {
	cfg := s.set.Get()
	user := currentUser(r)
	access := s.userAccess(user)
	if !domain.CanRegister(cfg.NewRegistrationMode, user != nil, access) {
		s.showLogin(w, r, http.StatusForbidden, "Регистрация новых пользователей сейчас закрыта.", "")
		return
	}
	_ = r.ParseForm()
	f := registerForm{
		Nick:          domain.NormalizeNickInput(r.PostFormValue("nick")),
		Pass:          r.PostFormValue("password"),
		Pass2:         r.PostFormValue("password2"),
		Email:         strings.TrimSpace(r.PostFormValue("email")),
		Name:          strings.TrimSpace(r.PostFormValue("name")),
		Location:      strings.TrimSpace(r.PostFormValue("location")),
		ICQ:           strings.TrimSpace(r.PostFormValue("icq")),
		URL:           strings.TrimSpace(r.PostFormValue("url")),
		Eye:           strings.TrimSpace(r.PostFormValue("eye")),
		Hair:          strings.TrimSpace(r.PostFormValue("hair")),
		Height:        strings.TrimSpace(r.PostFormValue("height")),
		About:         strings.TrimSpace(r.PostFormValue("about")),
		PublicEmail:   strings.TrimSpace(r.PostFormValue("public_email")),
		BirthYear:     strings.TrimSpace(r.PostFormValue("birth_year")),
		Sex:           r.PostFormValue("sex"),
		AllowRecovery: r.PostFormValue("allow_recovery") != "",
	}
	fail := func(msg string) { s.showRegister(w, r, http.StatusBadRequest, f.asMap(), msg) }
	if f.Nick == "" {
		fail("Укажите ник.")
		return
	}
	if err := domain.ValidateNick(f.Nick, cfg); err != nil {
		fail(err.Error())
		return
	}
	if domain.HasGuestPrefix(f.Nick, cfg.GuestNick) {
		fail("Нельзя регистрировать ники, начинающиеся с гостевого префикса.")
		return
	}
	if _, err := s.st.GetUserByNick(r.Context(), f.Nick); err == nil {
		fail("Этот ник уже зарегистрирован.")
		return
	} else if !errors.Is(err, store.ErrNotFound) {
		s.log.Warn("check nick", "err", err)
		fail("Временная ошибка, попробуйте ещё раз.")
		return
	}
	key := domain.CanonicalNick(f.Nick)
	if nicks, err := s.st.FindUserNicksByConfusable(r.Context(), key); err == nil && len(nicks) > 0 {
		fail("Есть похожий зарегистрированный ник: " + nicks[0])
		return
	}
	for _, n := range s.hub.OnlineNicks() {
		if domain.CanonicalNick(n) == key {
			fail("В чате уже есть похожий ник: " + n)
			return
		}
	}
	if runeLen(f.Pass) < cfg.PasswordMinLength {
		fail(fmt.Sprintf("Пароль должен быть не короче %d символов.", cfg.PasswordMinLength))
		return
	}
	if runeLen(f.Pass) > 128 {
		fail("Пароль слишком длинный.")
		return
	}
	if f.Pass != f.Pass2 {
		fail("Пароли не совпадают.")
		return
	}
	if !domain.ValidEmail(f.Email) {
		fail("Введите корректный e-mail.")
		return
	}
	if f.PublicEmail != "" && !domain.ValidEmail(f.PublicEmail) {
		fail("Публичный e-mail указан некорректно.")
		return
	}
	if f.Name == "" || runeLen(f.Name) > 100 {
		fail("Укажите имя (не длиннее 100 символов).")
		return
	}
	year, ok := parseBirthYear(f.BirthYear)
	if !ok {
		fail("Некорректный год рождения.")
		return
	}
	sex := parseSex(f.Sex)
	if runeLen(f.Location) > 100 || runeLen(f.ICQ) > 20 || runeLen(f.Eye) > 20 ||
		runeLen(f.Hair) > 20 || runeLen(f.Height) > 20 || runeLen(f.About) > 4096 {
		fail("Одно из полей анкеты слишком длинное.")
		return
	}
	if f.ICQ != "" {
		for _, c := range f.ICQ {
			if c < '0' || c > '9' {
				fail("ICQ должен состоять из цифр.")
				return
			}
		}
	}
	if !validURL(f.URL) {
		fail("Ссылка должна начинаться с http:// или https:// и не содержать пробелов.")
		return
	}
	if f.URL != "" && runeLen(f.URL) > 500 {
		fail("Слишком длинная ссылка.")
		return
	}
	hash, err := auth.HashPassword(f.Pass)
	if err != nil {
		s.log.Error("hash password", "err", err)
		fail("Внутренняя ошибка, попробуйте ещё раз.")
		return
	}
	profile := domain.Profile{
		Name: f.Name, BirthYear: year, PublicEmail: f.PublicEmail,
		AllowPasswordRecovery: f.AllowRecovery, Location: f.Location,
		Sex: sex, ICQ: f.ICQ, URL: f.URL, Eye: f.Eye, Hair: f.Hair,
		Height: f.Height, About: f.About,
	}
	us := domain.DefaultUserSettings(cfg)
	themeFromCookie := ""
	if currentUser(r) == nil {
		themeFromCookie = s.themeCookie(r)
		if themeFromCookie != "" {
			us.Theme = themeFromCookie
		}
	}
	newUser := &store.User{
		Nick: f.Nick, NickLower: strings.ToLower(f.Nick), NickConfusable: key,
		Email: f.Email, PasswordHash: hash, Access: 0,
		CreatedAt: time.Now().Unix(), ProfileJSON: profile.JSON(),
		SettingsJSON: us.JSON(),
	}
	id, err := s.st.CreateUser(r.Context(), newUser)
	if err != nil {
		s.log.Warn("create user", "err", err)
		fail("Не удалось создать пользователя. Возможно, ник уже занят.")
		return
	}
	newUser.ID = id
	if s.stats != nil {
		s.stats.RecordRegistration(time.Now())
	}
	if currentUser(r) != nil {
		// Logged-in users (e.g. admins with newreg-restricted registration) create
		// an account without switching their own session.
		s.redirectWithFlash(w, r, "/profile", "ok", "Пользователь "+f.Nick+" зарегистрирован.")
		return
	}
	now := time.Now()
	if err := s.st.UpdateUserLastLogin(r.Context(), id, now.Unix()); err != nil {
		s.log.Warn("update registration login", "err", err)
	}
	if err := s.st.UpdateUserLastIPHost(r.Context(), id, s.clientIP(r), ""); err != nil {
		s.log.Warn("update registration ip", "err", err)
	}
	_, err = s.rotateSession(w, r, func(sess *store.Session) {
		sess.Auth = true
		sess.UserID = &id
		sess.Nick = f.Nick
		sess.Remember = false
		sess.DataJSON = "{}"
		sess.LastSeenAt = now.Unix()
		sess.ExpiresAt = now.Add(sessionTTL).Unix()
	})
	if err != nil {
		s.log.Error("rotate session after register", "err", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	if themeFromCookie != "" {
		s.clearThemeCookie(w)
	}
	redirect(w, r, "/chat")
}

var _ = json.Valid
