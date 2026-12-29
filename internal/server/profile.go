package server

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"chat.php.spb/internal/auth"
	"chat.php.spb/internal/domain"
	"chat.php.spb/internal/store"
)

func (s *Server) handleProfileGet(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		s.redirectWithFlash(w, r, "/", "error", "Войдите, чтобы открыть профиль.")
		return
	}
	cfg := s.set.Get()
	access := s.userAccess(user)
	profile := domain.LoadProfile(user.ProfileJSON)
	us := domain.LoadUserSettings(user.SettingsJSON, cfg)
	domain.SanitizeUserSettings(&us, 1000, cfg)
	photos, err := s.st.ListProfilePhotosByUser(r.Context(), user.ID)
	if err != nil {
		s.log.Warn("list own profile photos", "err", err)
	}
	viewers, totalViews, uniqueViewers := s.loadProfileViews(r.Context(), user.ID)
	ignores, err := s.st.ListIgnores(r.Context(), user.ID)
	if err != nil {
		s.log.Warn("list ignores", "err", err)
	}
	ignoreNicks := make([]string, 0, len(ignores))
	for _, it := range ignores {
		ignoreNicks = append(ignoreNicks, it.TargetNick)
	}
	years := make([]int, 0, 100)
	nowYear := time.Now().Year()
	for y := nowYear; y >= 1930; y-- {
		years = append(years, y)
	}
	var marriage *store.Marriage
	marriagePartner := ""
	if m, err := s.st.ActiveMarriageForUser(r.Context(), user.ID); err == nil {
		marriage = m
		marriagePartner = marriagePartnerNick(m, user.ID)
	} else if !errors.Is(err, store.ErrNotFound) {
		s.log.Warn("load profile marriage", "err", err)
	}
	s.render(w, r, http.StatusOK, "profile", map[string]any{
		"Title":              "Профиль",
		"Profile":            profile,
		"Settings":           us,
		"Themes":             domain.AllowedThemes,
		"Fonts":              domain.AllowedFonts,
		"Colors":             domain.AllowedColors,
		"NickBGs":            domain.AllowedNickBackgrounds,
		"TextBGs":            domain.AllowedTextBackgrounds,
		"Ignores":            ignoreNicks,
		"Years":              years,
		"PasswordMin":        cfg.PasswordMinLength,
		"EventRows":          buildProfileEventRows(us, cfg),
		"Photos":             profilePhotoViews(photos),
		"PhotoTarget":        photoTargetFromUser(user),
		"CanUploadPhotos":    true,
		"ProfileViewers":     viewers,
		"ProfileViewsTotal":  totalViews,
		"ProfileViewsUnique": uniqueViewers,
		"Marriage":           marriage,
		"MarriagePartner":    marriagePartner,
		"CanInvisible":       access >= cfg.AccessLevel("invisible"),
	})
}

func (s *Server) handleProfilePost(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		s.redirectWithFlash(w, r, "/", "error", "Войдите.")
		return
	}
	_ = r.ParseForm()
	profile := domain.LoadProfile(user.ProfileJSON)
	email := strings.TrimSpace(r.PostFormValue("email"))
	name := strings.TrimSpace(r.PostFormValue("name"))
	location := strings.TrimSpace(r.PostFormValue("location"))
	icq := strings.TrimSpace(r.PostFormValue("icq"))
	urlStr := strings.TrimSpace(r.PostFormValue("url"))
	eye := strings.TrimSpace(r.PostFormValue("eye"))
	hair := strings.TrimSpace(r.PostFormValue("hair"))
	height := strings.TrimSpace(r.PostFormValue("height"))
	about := strings.TrimSpace(r.PostFormValue("about"))
	publicEmail := strings.TrimSpace(r.PostFormValue("public_email"))
	year, ok := parseBirthYear(r.PostFormValue("birth_year"))
	if !ok {
		s.redirectWithFlash(w, r, "/profile", "error", "Некорректный год рождения.")
		return
	}
	sex := parseSex(r.PostFormValue("sex"))
	if !domain.ValidEmail(email) {
		s.redirectWithFlash(w, r, "/profile", "error", "Введите корректный e-mail.")
		return
	}
	if publicEmail != "" && !domain.ValidEmail(publicEmail) {
		s.redirectWithFlash(w, r, "/profile", "error", "Публичный e-mail указан некорректно.")
		return
	}
	if name == "" || runeLen(name) > 100 {
		s.redirectWithFlash(w, r, "/profile", "error", "Укажите имя (не длиннее 100 символов).")
		return
	}
	if runeLen(location) > 100 || runeLen(icq) > 20 || runeLen(eye) > 20 ||
		runeLen(hair) > 20 || runeLen(height) > 20 || runeLen(about) > 4096 || runeLen(urlStr) > 500 {
		s.redirectWithFlash(w, r, "/profile", "error", "Одно из полей слишком длинное.")
		return
	}
	if icq != "" {
		for _, c := range icq {
			if c < '0' || c > '9' {
				s.redirectWithFlash(w, r, "/profile", "error", "ICQ должен состоять из цифр.")
				return
			}
		}
	}
	if !validURL(urlStr) {
		s.redirectWithFlash(w, r, "/profile", "error", "Ссылка должна начинаться с http:// или https://.")
		return
	}
	profile.Name = name
	profile.BirthYear = year
	profile.Location = location
	profile.Sex = sex
	profile.ICQ = icq
	profile.URL = urlStr
	profile.Eye = eye
	profile.Hair = hair
	profile.Height = height
	profile.About = about
	profile.PublicEmail = publicEmail
	profile.AllowPasswordRecovery = r.PostFormValue("allow_recovery") != ""
	if err := s.st.UpdateUserEmail(r.Context(), user.ID, email); err != nil {
		s.log.Error("update email", "err", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	if err := s.st.UpdateUserProfileJSON(r.Context(), user.ID, profile.JSON()); err != nil {
		s.log.Error("update profile", "err", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	if err := s.st.UpdateProfilePhotoSex(r.Context(), user.ID, profile.Sex); err != nil {
		s.log.Warn("sync profile photo sex", "err", err)
	}
	s.hub.RefreshUser(r.Context(), user.ID)
	s.redirectWithFlash(w, r, "/profile", "ok", "Анкета сохранена.")
}

func listHas(list []string, v string) bool {
	for _, x := range list {
		if strings.EqualFold(x, v) {
			return true
		}
	}
	return false
}

func parseStyleForm(r *http.Request, prefix string, cur domain.Style) domain.Style {
	st := cur
	if v := strings.TrimSpace(r.PostFormValue(prefix + "_font")); v != "" {
		st.Font = v
	}
	st.Bold = r.PostFormValue(prefix+"_bold") != ""
	if v := strings.TrimSpace(r.PostFormValue(prefix + "_size")); v != "" {
		n := 0
		for _, c := range v {
			if c < '0' || c > '9' {
				n = -1
				break
			}
			n = n*10 + int(c-'0')
			if n > 1000 {
				n = -1
				break
			}
		}
		if n > 0 {
			st.Size = n
		}
	}
	st.Color = strings.TrimSpace(r.PostFormValue(prefix + "_color"))
	st.Color2 = strings.TrimSpace(r.PostFormValue(prefix + "_color2"))
	st.Color3 = strings.TrimSpace(r.PostFormValue(prefix + "_color3"))
	st.Background = strings.TrimSpace(r.PostFormValue(prefix + "_bg"))
	return st
}

func (s *Server) handleProfileSettingsPost(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		s.redirectWithFlash(w, r, "/", "error", "Войдите.")
		return
	}
	cfg := s.set.Get()
	access := s.userAccess(user)
	us := domain.LoadUserSettings(user.SettingsJSON, cfg)
	applyUserSettingsForm(r, &us, cfg)
	domain.SanitizeUserSettings(&us, access, cfg)
	if err := s.st.UpdateUserSettingsJSON(r.Context(), user.ID, us.JSON()); err != nil {
		s.log.Error("save user settings", "err", err)
		s.redirectWithFlash(w, r, "/profile", "error", "Не удалось сохранить настройки.")
		return
	}
	s.hub.RefreshUser(r.Context(), user.ID)
	s.redirectWithFlash(w, r, "/profile", "ok", "Настройки сохранены.")
}

func parseIntForm(s string) (int, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, errors.New("empty")
	}
	neg := false
	if s[0] == '-' {
		neg = true
		s = s[1:]
	}
	if s == "" {
		return 0, errors.New("bad")
	}
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, errors.New("bad")
		}
		n = n*10 + int(c-'0')
		if n > 1000000 {
			return 0, errors.New("bad")
		}
	}
	if neg {
		n = -n
	}
	return n, nil
}

func (s *Server) handleProfilePasswordPost(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		s.redirectWithFlash(w, r, "/", "error", "Войдите.")
		return
	}
	cfg := s.set.Get()
	_ = r.ParseForm()
	cur := r.PostFormValue("current_password")
	newPass := r.PostFormValue("new_password")
	newPass2 := r.PostFormValue("new_password2")
	ok, err := auth.VerifyPassword(cur, user.PasswordHash)
	if err != nil || !ok {
		s.redirectWithFlash(w, r, "/profile", "error", "Текущий пароль неверен.")
		return
	}
	if runeLen(newPass) < cfg.PasswordMinLength {
		s.redirectWithFlash(w, r, "/profile", "error",
			fmt.Sprintf("Новый пароль должен быть не короче %d символов.", cfg.PasswordMinLength))
		return
	}
	if runeLen(newPass) > 128 {
		s.redirectWithFlash(w, r, "/profile", "error", "Новый пароль слишком длинный.")
		return
	}
	if newPass != newPass2 {
		s.redirectWithFlash(w, r, "/profile", "error", "Новые пароли не совпадают.")
		return
	}
	hash, err := auth.HashPassword(newPass)
	if err != nil {
		s.log.Error("hash password", "err", err)
		s.redirectWithFlash(w, r, "/profile", "error", "Внутренняя ошибка.")
		return
	}
	if err := s.st.UpdateUserPassword(r.Context(), user.ID, hash); err != nil {
		s.log.Error("update password", "err", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	if err := s.st.DeletePasswordResetsForUser(r.Context(), user.ID); err != nil {
		s.log.Warn("delete password resets", "err", err)
	}
	if rs := currentSession(r); rs != nil {
		if _, err := s.st.DeleteOtherSessions(r.Context(), user.ID, rs.Sess.ID); err != nil {
			s.log.Warn("delete other sessions", "err", err)
		}
	}
	s.redirectWithFlash(w, r, "/profile", "ok", "Пароль изменён. Остальные сессии завершены.")
}

func (s *Server) handleProfileDeletePost(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		s.redirectWithFlash(w, r, "/", "error", "Войдите.")
		return
	}
	_ = r.ParseForm()
	pass := r.PostFormValue("password")
	if r.PostFormValue("confirm") == "" {
		s.redirectWithFlash(w, r, "/profile", "error", "Подтвердите удаление аккаунта.")
		return
	}
	ok, err := auth.VerifyPassword(pass, user.PasswordHash)
	if err != nil || !ok {
		s.redirectWithFlash(w, r, "/profile", "error", "Пароль неверен.")
		return
	}
	uid := user.ID
	photoFiles, nickFile := s.loadUserMediaFiles(r.Context(), uid)
	if err := s.st.DeleteUser(r.Context(), uid); err != nil {
		s.log.Error("delete user", "err", err)
		s.redirectWithFlash(w, r, "/profile", "error", "Не удалось удалить аккаунт.")
		return
	}
	for _, name := range photoFiles {
		s.removeMediaFile("photos", name)
	}
	if nickFile != "" {
		s.removeMediaFile("nicks", nickFile)
	}
	s.hub.RefreshUser(r.Context(), uid)
	if _, err := s.rotateSession(w, r, nil); err != nil {
		s.log.Error("rotate session after delete", "err", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	s.redirectWithFlash(w, r, "/", "ok", "Аккаунт удалён.")
}

func (s *Server) handleProfileIgnoreRemove(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		s.redirectWithFlash(w, r, "/", "error", "Войдите.")
		return
	}
	_ = r.ParseForm()
	nick := strings.TrimSpace(r.PostFormValue("nick"))
	if nick == "" {
		s.redirectWithFlash(w, r, "/profile", "error", "Ник не указан.")
		return
	}
	if err := s.st.RemoveIgnore(r.Context(), user.ID, nick); err != nil {
		s.log.Warn("remove ignore", "err", err)
		s.redirectWithFlash(w, r, "/profile", "error", "Не удалось удалить игнор.")
		return
	}
	s.hub.RefreshUser(r.Context(), user.ID)
	s.redirectWithFlash(w, r, "/profile", "ok", "Игнор снят: "+nick)
}

var _ = store.ErrNotFound
