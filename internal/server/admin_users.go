package server

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"chat.php.spb/internal/auth"
	"chat.php.spb/internal/domain"
	"chat.php.spb/internal/store"
)

type adminUserRow struct {
	ID           int64
	Nick         string
	Level        int
	Good         int
	Online       bool
	Email        string
	CreatedAt    int64
	LastLoginAt  int64
	IsOwner      bool
	AdminBlocked bool
}

func adminUserURL(id int64) string {
	return "/admin/users/" + strconv.FormatInt(id, 10)
}

func (s *Server) handleAdminUsersList(w http.ResponseWriter, r *http.Request) {
	_, access, ok := s.requireRight(w, r, "adminview")
	if !ok {
		return
	}
	cfg := s.set.Get()
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	page := parseAdminPage(r)
	offset := (page - 1) * adminPageSize
	users, total, err := s.st.ListUsers(r.Context(), query, offset, adminPageSize)
	if err != nil {
		s.log.Warn("list users", "err", err)
		s.renderMessage(w, r, http.StatusInternalServerError, "Ошибка", "Не удалось загрузить список пользователей.")
		return
	}
	pages := adminPageCount(total, adminPageSize)
	if total > 0 && page > pages {
		page = pages
		offset = (page - 1) * adminPageSize
		users, total, err = s.st.ListUsers(r.Context(), query, offset, adminPageSize)
		if err != nil {
			s.log.Warn("list users", "err", err)
			s.renderMessage(w, r, http.StatusInternalServerError, "Ошибка", "Не удалось загрузить список пользователей.")
			return
		}
	}
	onlineSet := map[string]bool{}
	for _, nick := range s.hub.OnlineNicks() {
		onlineSet[domain.CanonicalNick(nick)] = true
	}
	rows := make([]adminUserRow, 0, len(users))
	for i := range users {
		u := &users[i]
		rows = append(rows, adminUserRow{
			ID:           u.ID,
			Nick:         u.Nick,
			Level:        s.userAccess(u),
			Good:         u.Good,
			Online:       onlineSet[domain.CanonicalNick(u.Nick)],
			Email:        u.Email,
			CreatedAt:    u.CreatedAt,
			LastLoginAt:  u.LastLoginAt,
			IsOwner:      s.isOwner(u),
			AdminBlocked: u.AdminBlocked,
		})
	}
	showEmail := access >= cfg.AccessLevel("userbase")
	cols := 7
	if showEmail {
		cols++
	}
	s.render(w, r, http.StatusOK, "admin_users", map[string]any{
		"Title":     "Пользователи",
		"AdminTab":  "users",
		"Users":     rows,
		"Total":     total,
		"Query":     query,
		"ShowEmail": showEmail,
		"Cols":      cols,
		"Pager":     newAdminPager("/admin/users", query, page, adminPageSize, total),
	})
}

func (s *Server) handleAdminUserGet(w http.ResponseWriter, r *http.Request) {
	actor, access, ok := s.requireRight(w, r, "adminview")
	if !ok {
		return
	}
	id, ok := parsePathID(r, "id")
	if !ok {
		s.renderMessage(w, r, http.StatusNotFound, "Не найдено", "Пользователь не найден.")
		return
	}
	target, err := s.st.GetUserByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			s.renderMessage(w, r, http.StatusNotFound, "Не найдено", "Пользователь не найден.")
			return
		}
		s.log.Warn("load user", "id", id, "err", err)
		s.renderMessage(w, r, http.StatusInternalServerError, "Ошибка", "Не удалось загрузить пользователя.")
		return
	}
	cfg := s.set.Get()
	canManage := s.canManageUser(actor, access, target)
	showBase := access >= cfg.AccessLevel("userbase")
	hasRight := func(key string) bool { return access >= cfg.AccessLevel(key) }
	canBan := hasRight("addban") && !s.isOwner(target)
	banURL := ""
	if canBan {
		banURL = "/admin/bans?nick=" + url.QueryEscape(target.Nick)
	}
	s.render(w, r, http.StatusOK, "admin_user", map[string]any{
		"Title":            "Пользователь: " + target.Nick,
		"AdminTab":         "users",
		"Target":           target,
		"TargetLevel":      s.userAccess(target),
		"TargetIsOwner":    s.isOwner(target),
		"Online":           s.nickOnline(target.Nick),
		"ShowBase":         showBase,
		"Profile":          domain.LoadProfile(target.ProfileJSON),
		"CanManage":        canManage,
		"ShowProfileForm":  canManage && hasRight("useredit"),
		"CanSettings":      canManage && hasRight("usersetup") && hasRight("useredit"),
		"CanEditGood":      canManage && hasRight("usergood"),
		"CanResetPassword": canManage && hasRight("usernewpass"),
		"CanDelete":        canManage && hasRight("userdelete"),
		"CanBan":           canBan,
		"BanURL":           banURL,
		"PasswordMin":      cfg.PasswordMinLength,
	})
}

func (s *Server) adminUserFromPath(w http.ResponseWriter, r *http.Request) (*store.User, bool) {
	id, ok := parsePathID(r, "id")
	if !ok {
		s.redirectWithFlash(w, r, "/admin/users", "error", "Пользователь не найден.")
		return nil, false
	}
	target, err := s.st.GetUserByID(r.Context(), id)
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			s.log.Warn("load user", "id", id, "err", err)
		}
		s.redirectWithFlash(w, r, "/admin/users", "error", "Пользователь не найден.")
		return nil, false
	}
	return target, true
}

func (s *Server) requireManageUser(w http.ResponseWriter, r *http.Request, actor *store.User, access int, target *store.User) bool {
	if s.canManageUser(actor, access, target) {
		return true
	}
	s.redirectWithFlash(w, r, adminUserURL(target.ID), "error",
		"Нельзя изменять этого пользователя: он владелец или его уровень не ниже вашего.")
	return false
}

func (s *Server) handleAdminUserProfilePost(w http.ResponseWriter, r *http.Request) {
	actor, access, ok := s.requireRight(w, r, "useredit")
	if !ok {
		return
	}
	target, ok := s.adminUserFromPath(w, r)
	if !ok {
		return
	}
	if !s.requireManageUser(w, r, actor, access, target) {
		return
	}
	_ = r.ParseForm()
	cfg := s.set.Get()
	showBase := access >= cfg.AccessLevel("userbase")

	email := target.Email
	if showBase {
		email = strings.TrimSpace(r.PostFormValue("email"))
		if !domain.ValidEmail(email) {
			s.redirectWithFlash(w, r, adminUserURL(target.ID), "error", "Введите корректный e-mail.")
			return
		}
	}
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
		s.redirectWithFlash(w, r, adminUserURL(target.ID), "error", "Некорректный год рождения.")
		return
	}
	sex := parseSex(r.PostFormValue("sex"))
	if publicEmail != "" && !domain.ValidEmail(publicEmail) {
		s.redirectWithFlash(w, r, adminUserURL(target.ID), "error", "Публичный e-mail указан некорректно.")
		return
	}
	if name == "" || runeLen(name) > 100 {
		s.redirectWithFlash(w, r, adminUserURL(target.ID), "error", "Укажите имя (не длиннее 100 символов).")
		return
	}
	if runeLen(location) > 100 || runeLen(icq) > 20 || runeLen(eye) > 20 ||
		runeLen(hair) > 20 || runeLen(height) > 20 || runeLen(about) > 4096 || runeLen(urlStr) > 500 {
		s.redirectWithFlash(w, r, adminUserURL(target.ID), "error", "Одно из полей анкеты слишком длинное.")
		return
	}
	if icq != "" {
		for _, c := range icq {
			if c < '0' || c > '9' {
				s.redirectWithFlash(w, r, adminUserURL(target.ID), "error", "ICQ должен состоять из цифр.")
				return
			}
		}
	}
	if !validURL(urlStr) {
		s.redirectWithFlash(w, r, adminUserURL(target.ID), "error", "Ссылка должна начинаться с http:// или https://.")
		return
	}
	profile := domain.LoadProfile(target.ProfileJSON)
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

	if showBase {
		if err := s.st.UpdateUserEmail(r.Context(), target.ID, email); err != nil {
			s.log.Error("update user email", "id", target.ID, "err", err)
			s.redirectWithFlash(w, r, adminUserURL(target.ID), "error", "Не удалось сохранить e-mail.")
			return
		}
	}
	if err := s.st.UpdateUserProfileJSON(r.Context(), target.ID, profile.JSON()); err != nil {
		s.log.Error("update user profile", "id", target.ID, "err", err)
		s.redirectWithFlash(w, r, adminUserURL(target.ID), "error", "Не удалось сохранить анкету.")
		return
	}
	if err := s.st.UpdateProfilePhotoSex(r.Context(), target.ID, profile.Sex); err != nil {
		s.log.Warn("sync admin profile photo sex", "err", err)
	}
	s.hub.RefreshUser(r.Context(), target.ID)
	s.adminLogAction(r.Context(), actor, "useredit", target.Nick, "изменена анкета", s.clientIP(r))
	s.redirectWithFlash(w, r, adminUserURL(target.ID), "ok", "Анкета сохранена.")
}

func (s *Server) handleAdminUserGoodPost(w http.ResponseWriter, r *http.Request) {
	actor, access, ok := s.requireRight(w, r, "usergood")
	if !ok {
		return
	}
	target, ok := s.adminUserFromPath(w, r)
	if !ok {
		return
	}
	if !s.requireManageUser(w, r, actor, access, target) {
		return
	}
	_ = r.ParseForm()
	good, err := parseIntForm(r.PostFormValue("good"))
	if err != nil || good < 0 || good > 3 {
		s.redirectWithFlash(w, r, adminUserURL(target.ID), "error", "Укажите статус good от 0 до 3.")
		return
	}
	if err := s.st.UpdateUserGood(r.Context(), target.ID, good); err != nil {
		s.log.Error("update user good", "id", target.ID, "err", err)
		s.redirectWithFlash(w, r, adminUserURL(target.ID), "error", "Не удалось сохранить статус good.")
		return
	}
	s.hub.RefreshUser(r.Context(), target.ID)
	s.adminLogAction(r.Context(), actor, "usergood", target.Nick, fmt.Sprintf("good: %d → %d", target.Good, good), s.clientIP(r))
	s.redirectWithFlash(w, r, adminUserURL(target.ID), "ok", "Статус good обновлён.")
}

func (s *Server) handleAdminUserPasswordPost(w http.ResponseWriter, r *http.Request) {
	actor, access, ok := s.requireRight(w, r, "usernewpass")
	if !ok {
		return
	}
	target, ok := s.adminUserFromPath(w, r)
	if !ok {
		return
	}
	if !s.requireManageUser(w, r, actor, access, target) {
		return
	}
	_ = r.ParseForm()
	cfg := s.set.Get()
	newPass := r.PostFormValue("new_password")
	newPass2 := r.PostFormValue("new_password2")
	if runeLen(newPass) < cfg.PasswordMinLength {
		s.redirectWithFlash(w, r, adminUserURL(target.ID), "error",
			fmt.Sprintf("Пароль должен быть не короче %d символов.", cfg.PasswordMinLength))
		return
	}
	if runeLen(newPass) > 128 {
		s.redirectWithFlash(w, r, adminUserURL(target.ID), "error", "Пароль слишком длинный.")
		return
	}
	if newPass != newPass2 {
		s.redirectWithFlash(w, r, adminUserURL(target.ID), "error", "Пароли не совпадают.")
		return
	}
	hash, err := auth.HashPassword(newPass)
	if err != nil {
		s.log.Error("hash password", "err", err)
		s.redirectWithFlash(w, r, adminUserURL(target.ID), "error", "Внутренняя ошибка.")
		return
	}
	if err := s.st.UpdateUserPassword(r.Context(), target.ID, hash); err != nil {
		s.log.Error("update user password", "id", target.ID, "err", err)
		s.redirectWithFlash(w, r, adminUserURL(target.ID), "error", "Не удалось изменить пароль.")
		return
	}
	if _, err := s.st.DeleteOtherSessions(r.Context(), target.ID, ""); err != nil {
		s.log.Warn("delete user sessions", "id", target.ID, "err", err)
	}
	_ = s.st.DeletePasswordResetsForUser(r.Context(), target.ID)
	s.hub.KickUser(target.ID, "Смена пароля", "Пароль изменён администратором. Войдите заново.", "/")
	s.adminLogAction(r.Context(), actor, "usernewpass", target.Nick, "пароль изменён, сессии завершены", s.clientIP(r))
	s.redirectWithFlash(w, r, adminUserURL(target.ID), "ok", "Пароль изменён. Все сессии пользователя завершены.")
}

func (s *Server) handleAdminUserDeletePost(w http.ResponseWriter, r *http.Request) {
	actor, access, ok := s.requireRight(w, r, "userdelete")
	if !ok {
		return
	}
	target, ok := s.adminUserFromPath(w, r)
	if !ok {
		return
	}
	if !s.requireManageUser(w, r, actor, access, target) {
		return
	}
	_ = r.ParseForm()
	if r.PostFormValue("confirm") == "" {
		s.redirectWithFlash(w, r, adminUserURL(target.ID), "error", "Подтвердите удаление пользователя.")
		return
	}
	nick := target.Nick
	photoFiles, nickFile := s.loadUserMediaFiles(r.Context(), target.ID)
	if err := s.st.DeleteUser(r.Context(), target.ID); err != nil {
		s.log.Error("delete user", "id", target.ID, "err", err)
		s.redirectWithFlash(w, r, adminUserURL(target.ID), "error", "Не удалось удалить пользователя.")
		return
	}
	for _, name := range photoFiles {
		s.removeMediaFile("photos", name)
	}
	if nickFile != "" {
		s.removeMediaFile("nicks", nickFile)
	}
	s.hub.RefreshUser(r.Context(), target.ID)
	s.adminLogAction(r.Context(), actor, "userdelete", nick, "аккаунт удалён", s.clientIP(r))
	s.redirectWithFlash(w, r, "/admin/users", "ok", "Пользователь "+nick+" удалён.")
}
