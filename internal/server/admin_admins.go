package server

import (
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"chat.php.spb/internal/store"
)

type adminListRow struct {
	store.User
	Level      int
	Online     bool
	IsOwner    bool
	CanEdit    bool
	CanBlock   bool
	CanUnblock bool
	EditURL    string
}

type adminEditTarget struct {
	ID           int64
	Nick         string
	Access       int
	EditLevel    int
	SuspendLevel int
	AdminNote    string
	AdminBlocked bool
	AdminSince   int64
	AdminBy      string
}

func (s *Server) canEditAdmin(actor *store.User, actorAccess int, target *store.User) bool {
	if !s.canManageUser(actor, actorAccess, target) {
		return false
	}
	if s.isOwner(actor) {
		return true
	}
	if actor.EditLevel <= 0 {
		return false
	}
	return s.adminTargetLevel(target) <= actor.EditLevel
}

func (s *Server) canBlockAdmin(actor *store.User, actorAccess int, target *store.User) bool {
	if !s.canManageUser(actor, actorAccess, target) {
		return false
	}
	if s.isOwner(actor) {
		return true
	}
	if actor.SuspendLevel <= 0 {
		return false
	}
	return s.adminTargetLevel(target) <= actor.SuspendLevel
}

func (s *Server) handleAdminAdminsGet(w http.ResponseWriter, r *http.Request) {
	actor, access, ok := s.requireAnyRight(w, r, "adminview", "admin")
	if !ok {
		return
	}
	cfg := s.set.Get()
	actorOwner := s.isOwner(actor)
	canModify := actorOwner || access >= cfg.AccessLevel("admin_list")

	var editTarget *adminEditTarget
	if editRaw := strings.TrimSpace(r.URL.Query().Get("edit")); editRaw != "" {
		if !canModify {
			s.renderMessage(w, r, http.StatusForbidden, "Доступ запрещён",
				"Редактирование администраторов доступно с правом admin_list.")
			return
		}
		id, err := strconv.ParseInt(editRaw, 10, 64)
		if err != nil || id <= 0 {
			s.redirectWithFlash(w, r, "/admin/admins", "error", "Администратор не найден.")
			return
		}
		target, err := s.st.GetUserByID(r.Context(), id)
		if err != nil {
			if !errors.Is(err, store.ErrNotFound) {
				s.log.Warn("load admin target", "id", id, "err", err)
			}
			s.redirectWithFlash(w, r, "/admin/admins", "error", "Администратор не найден.")
			return
		}
		if target.Access <= 0 && !s.isOwner(target) {
			s.redirectWithFlash(w, r, "/admin/admins", "error", "Пользователь не является администратором.")
			return
		}
		if !s.canEditAdmin(actor, access, target) {
			s.redirectWithFlash(w, r, "/admin/admins", "error",
				"Нельзя редактировать владельца или администратора не ниже вашего уровня.")
			return
		}
		editTarget = &adminEditTarget{
			ID:           target.ID,
			Nick:         target.Nick,
			Access:       target.Access,
			EditLevel:    target.EditLevel,
			SuspendLevel: target.SuspendLevel,
			AdminNote:    target.AdminNote,
			AdminBlocked: target.AdminBlocked,
			AdminSince:   target.AdminSince,
			AdminBy:      target.AdminBy,
		}
	}

	admins, err := s.st.ListAdmins(r.Context())
	if err != nil {
		s.log.Warn("list admins", "err", err)
		s.renderMessage(w, r, http.StatusInternalServerError, "Ошибка", "Не удалось загрузить список администраторов.")
		return
	}
	if s.ownerNick != "" {
		ownerInList := false
		for i := range admins {
			if s.isOwner(&admins[i]) {
				ownerInList = true
				break
			}
		}
		if !ownerInList {
			owner, err := s.st.GetUserByNick(r.Context(), s.ownerNick)
			if err == nil {
				admins = append(admins, *owner)
			} else if !errors.Is(err, store.ErrNotFound) {
				s.log.Warn("load owner user", "err", err)
			}
		}
	}

	maxAccess, maxEdit, maxSuspend := 1000, 1000, 1000
	if !actorOwner {
		maxAccess = access - 1
		if maxAccess > actor.EditLevel {
			maxAccess = actor.EditLevel
		}
		if maxAccess < 0 {
			maxAccess = 0
		}
		maxEdit = actor.EditLevel
		maxSuspend = actor.SuspendLevel
	}
	canPromote := canModify && (actorOwner || (actor.EditLevel > 0 && maxAccess >= 1))
	promoteAccess := 0
	if canPromote {
		promoteAccess = 100
		if promoteAccess > maxAccess {
			promoteAccess = maxAccess
		}
		if promoteAccess < 1 {
			promoteAccess = 1
		}
	}

	rows := make([]adminListRow, 0, len(admins))
	for i := range admins {
		u := admins[i]
		rows = append(rows, adminListRow{
			User:       u,
			Level:      s.userAccess(&u),
			Online:     s.nickOnline(u.Nick),
			IsOwner:    s.isOwner(&u),
			CanEdit:    canModify && s.canEditAdmin(actor, access, &u),
			CanBlock:   canModify && !u.AdminBlocked && s.canBlockAdmin(actor, access, &u),
			CanUnblock: actorOwner && u.AdminBlocked && !s.isOwner(&u),
			EditURL:    "/admin/admins?edit=" + strconv.FormatInt(u.ID, 10),
		})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Level != rows[j].Level {
			return rows[i].Level > rows[j].Level
		}
		return strings.ToLower(rows[i].Nick) < strings.ToLower(rows[j].Nick)
	})

	s.render(w, r, http.StatusOK, "admin_admins", map[string]any{
		"Title":         "Администраторы",
		"AdminTab":      "admins",
		"Rows":          rows,
		"CanModify":     canModify,
		"CanPromote":    canPromote,
		"MaxAccess":     maxAccess,
		"MaxEdit":       maxEdit,
		"MaxSuspend":    maxSuspend,
		"PromoteAccess": promoteAccess,
		"EditTarget":    editTarget,
	})
}

func parseAdminLevelField(r *http.Request, name, label string) (int, error) {
	raw := strings.TrimSpace(r.PostFormValue(name))
	if raw == "" {
		return 0, fmt.Errorf("укажите поле %s", label)
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 || n > 1000 {
		return 0, fmt.Errorf("поле %s должно быть от 0 до 1000", label)
	}
	return n, nil
}

func (s *Server) handleAdminAdminPromotePost(w http.ResponseWriter, r *http.Request) {
	actor, access, ok := s.requireRightOrOwner(w, r, "admin_list")
	if !ok {
		return
	}
	_ = r.ParseForm()
	nick := strings.TrimSpace(r.PostFormValue("nick"))
	if nick == "" {
		s.redirectWithFlash(w, r, "/admin/admins", "error", "Укажите ник пользователя.")
		return
	}
	target, err := s.st.GetUserByNick(r.Context(), nick)
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			s.log.Warn("load promote target", "nick", nick, "err", err)
		}
		s.redirectWithFlash(w, r, "/admin/admins", "error", "Пользователь с таким ником не найден.")
		return
	}
	if s.isOwner(target) {
		s.redirectWithFlash(w, r, "/admin/admins", "error", "Владелец неприкосновенен.")
		return
	}
	if target.Access > 0 {
		s.redirectWithFlash(w, r, "/admin/admins", "error", "Пользователь уже является администратором.")
		return
	}
	newAccess, err := parseAdminLevelField(r, "access", "access")
	if err != nil {
		s.redirectWithFlash(w, r, "/admin/admins", "error", err.Error()+".")
		return
	}
	newEdit, err := parseAdminLevelField(r, "edit", "edit")
	if err != nil {
		s.redirectWithFlash(w, r, "/admin/admins", "error", err.Error()+".")
		return
	}
	newSuspend, err := parseAdminLevelField(r, "suspend", "suspend")
	if err != nil {
		s.redirectWithFlash(w, r, "/admin/admins", "error", err.Error()+".")
		return
	}
	note := strings.TrimSpace(r.PostFormValue("note"))
	if runeLen(note) > 500 {
		s.redirectWithFlash(w, r, "/admin/admins", "error", "Комментарий длиннее 500 символов.")
		return
	}
	if newAccess == 0 {
		s.redirectWithFlash(w, r, "/admin/admins", "error", "Уровень доступа администратора должен быть больше 0.")
		return
	}
	if !s.isOwner(actor) {
		if actor.EditLevel <= 0 {
			s.redirectWithFlash(w, r, "/admin/admins", "error",
				"Назначение администраторов недоступно: ваш потолок edit равен 0.")
			return
		}
		if newAccess >= access {
			s.redirectWithFlash(w, r, "/admin/admins", "error",
				"Нельзя назначить администратора с уровнем не ниже вашего.")
			return
		}
		if newAccess > actor.EditLevel || newEdit > actor.EditLevel || newSuspend > actor.SuspendLevel {
			s.redirectWithFlash(w, r, "/admin/admins", "error",
				"Значения превышают ваш потолок edit/suspend.")
			return
		}
	}
	now := time.Now().Unix()
	target.Access = newAccess
	target.EditLevel = newEdit
	target.SuspendLevel = newSuspend
	target.AdminBlocked = false
	target.AdminBlockedBy = ""
	target.AdminBlockedAt = 0
	target.AdminNote = note
	target.AdminSince = now
	target.AdminBy = actor.Nick
	if err := s.st.UpdateUserAdmin(r.Context(), target); err != nil {
		s.log.Error("promote admin", "id", target.ID, "err", err)
		s.redirectWithFlash(w, r, "/admin/admins", "error", "Не удалось назначить администратора.")
		return
	}
	s.hub.RefreshUser(r.Context(), target.ID)
	s.adminLogAction(r.Context(), actor, "admin_promote", target.Nick,
		fmt.Sprintf("access=%d, edit=%d, suspend=%d", newAccess, newEdit, newSuspend), s.clientIP(r))
	s.notifyStaff("viewadminban",
		fmt.Sprintf("ADMIN: %s назначил администратора %s (access=%d, edit=%d, suspend=%d)",
			actor.Nick, target.Nick, newAccess, newEdit, newSuspend))
	s.redirectWithFlash(w, r, "/admin/admins", "ok", "Администратор "+target.Nick+" назначен.")
}

func (s *Server) handleAdminAdminUpdatePost(w http.ResponseWriter, r *http.Request) {
	actor, access, ok := s.requireRightOrOwner(w, r, "admin_list")
	if !ok {
		return
	}
	id, ok := parsePathID(r, "id")
	if !ok {
		s.redirectWithFlash(w, r, "/admin/admins", "error", "Администратор не найден.")
		return
	}
	editURL := "/admin/admins?edit=" + strconv.FormatInt(id, 10)
	target, err := s.st.GetUserByID(r.Context(), id)
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			s.log.Warn("load admin target", "id", id, "err", err)
		}
		s.redirectWithFlash(w, r, "/admin/admins", "error", "Администратор не найден.")
		return
	}
	if s.isOwner(target) {
		s.redirectWithFlash(w, r, "/admin/admins", "error", "Владельца нельзя редактировать.")
		return
	}
	if target.Access <= 0 {
		s.redirectWithFlash(w, r, "/admin/admins", "error", "Пользователь не является администратором.")
		return
	}
	if !s.canEditAdmin(actor, access, target) {
		s.redirectWithFlash(w, r, "/admin/admins", "error",
			"Нельзя редактировать администратора равного или более высокого уровня.")
		return
	}
	_ = r.ParseForm()
	newAccess, err := parseAdminLevelField(r, "access", "access")
	if err != nil {
		s.redirectWithFlash(w, r, editURL, "error", err.Error()+".")
		return
	}
	newEdit, err := parseAdminLevelField(r, "edit", "edit")
	if err != nil {
		s.redirectWithFlash(w, r, editURL, "error", err.Error()+".")
		return
	}
	newSuspend, err := parseAdminLevelField(r, "suspend", "suspend")
	if err != nil {
		s.redirectWithFlash(w, r, editURL, "error", err.Error()+".")
		return
	}
	note := strings.TrimSpace(r.PostFormValue("note"))
	if runeLen(note) > 500 {
		s.redirectWithFlash(w, r, editURL, "error", "Комментарий длиннее 500 символов.")
		return
	}
	if !s.isOwner(actor) {
		if newAccess >= access {
			s.redirectWithFlash(w, r, editURL, "error",
				"Нельзя установить уровень не ниже вашего.")
			return
		}
		if newAccess > actor.EditLevel || newEdit > actor.EditLevel || newSuspend > actor.SuspendLevel {
			s.redirectWithFlash(w, r, editURL, "error",
				"Значения превышают ваш потолок edit/suspend.")
			return
		}
	}
	if newAccess == 0 {
		target.Access = 0
		target.EditLevel = 0
		target.SuspendLevel = 0
		target.AdminNote = ""
		target.AdminSince = 0
		target.AdminBy = ""
		target.AdminBlocked = false
		target.AdminBlockedBy = ""
		target.AdminBlockedAt = 0
	} else {
		target.Access = newAccess
		target.EditLevel = newEdit
		target.SuspendLevel = newSuspend
		target.AdminNote = note
		if target.AdminSince == 0 {
			target.AdminSince = time.Now().Unix()
		}
		if target.AdminBy == "" {
			target.AdminBy = actor.Nick
		}
	}
	if err := s.st.UpdateUserAdmin(r.Context(), target); err != nil {
		s.log.Error("update admin", "id", target.ID, "err", err)
		s.redirectWithFlash(w, r, editURL, "error", "Не удалось сохранить изменения.")
		return
	}
	s.hub.RefreshUser(r.Context(), target.ID)
	if newAccess == 0 {
		s.adminLogAction(r.Context(), actor, "admin_edit", target.Nick, "администратор снят (access=0)", s.clientIP(r))
		s.notifyStaff("viewadminban",
			fmt.Sprintf("ADMIN: %s снял администратора %s", actor.Nick, target.Nick))
		s.redirectWithFlash(w, r, "/admin/admins", "ok", "Администратор "+target.Nick+" снят.")
		return
	}
	s.adminLogAction(r.Context(), actor, "admin_edit", target.Nick,
		fmt.Sprintf("access=%d, edit=%d, suspend=%d", newAccess, newEdit, newSuspend), s.clientIP(r))
	s.notifyStaff("viewadminban",
		fmt.Sprintf("ADMIN: %s изменил администратора %s (access=%d, edit=%d, suspend=%d)",
			actor.Nick, target.Nick, newAccess, newEdit, newSuspend))
	s.redirectWithFlash(w, r, "/admin/admins", "ok", "Администратор обновлён.")
}

func (s *Server) handleAdminAdminBlockPost(w http.ResponseWriter, r *http.Request) {
	actor, access, ok := s.requireRightOrOwner(w, r, "admin_list")
	if !ok {
		return
	}
	id, ok := parsePathID(r, "id")
	if !ok {
		s.redirectWithFlash(w, r, "/admin/admins", "error", "Администратор не найден.")
		return
	}
	target, err := s.st.GetUserByID(r.Context(), id)
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			s.log.Warn("load admin target", "id", id, "err", err)
		}
		s.redirectWithFlash(w, r, "/admin/admins", "error", "Администратор не найден.")
		return
	}
	if s.isOwner(target) {
		s.redirectWithFlash(w, r, "/admin/admins", "error", "Владельца нельзя заблокировать.")
		return
	}
	if target.Access <= 0 {
		s.redirectWithFlash(w, r, "/admin/admins", "error", "Пользователь не является администратором.")
		return
	}
	if target.AdminBlocked {
		s.redirectWithFlash(w, r, "/admin/admins", "info", "Администратор уже заблокирован.")
		return
	}
	if !s.canBlockAdmin(actor, access, target) {
		s.redirectWithFlash(w, r, "/admin/admins", "error",
			"Нельзя заблокировать администратора: цель не ниже вас или превышает ваш потолок suspend.")
		return
	}
	target.AdminBlocked = true
	target.AdminBlockedBy = actor.Nick
	target.AdminBlockedAt = time.Now().Unix()
	if err := s.st.UpdateUserAdmin(r.Context(), target); err != nil {
		s.log.Error("block admin", "id", target.ID, "err", err)
		s.redirectWithFlash(w, r, "/admin/admins", "error", "Не удалось заблокировать администратора.")
		return
	}
	s.hub.RefreshUser(r.Context(), target.ID)
	s.adminLogAction(r.Context(), actor, "admin_block", target.Nick, "администратор заблокирован", s.clientIP(r))
	s.notifyStaff("viewadminban",
		fmt.Sprintf("ADMIN: %s заблокировал администратора %s", actor.Nick, target.Nick))
	s.redirectWithFlash(w, r, "/admin/admins", "ok", "Администратор "+target.Nick+" заблокирован.")
}

func (s *Server) handleAdminAdminUnblockPost(w http.ResponseWriter, r *http.Request) {
	actor, _, ok := s.requireOwner(w, r)
	if !ok {
		return
	}
	id, ok := parsePathID(r, "id")
	if !ok {
		s.redirectWithFlash(w, r, "/admin/admins", "error", "Администратор не найден.")
		return
	}
	target, err := s.st.GetUserByID(r.Context(), id)
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			s.log.Warn("load admin target", "id", id, "err", err)
		}
		s.redirectWithFlash(w, r, "/admin/admins", "error", "Администратор не найден.")
		return
	}
	if s.isOwner(target) {
		s.redirectWithFlash(w, r, "/admin/admins", "error", "Владельца нельзя разблокировать.")
		return
	}
	if !target.AdminBlocked {
		s.redirectWithFlash(w, r, "/admin/admins", "info", "Администратор не заблокирован.")
		return
	}
	target.AdminBlocked = false
	target.AdminBlockedBy = ""
	target.AdminBlockedAt = 0
	if err := s.st.UpdateUserAdmin(r.Context(), target); err != nil {
		s.log.Error("unblock admin", "id", target.ID, "err", err)
		s.redirectWithFlash(w, r, "/admin/admins", "error", "Не удалось разблокировать администратора.")
		return
	}
	s.hub.RefreshUser(r.Context(), target.ID)
	s.adminLogAction(r.Context(), actor, "admin_unblock", target.Nick, "администратор разблокирован", s.clientIP(r))
	s.notifyStaff("viewadminban",
		fmt.Sprintf("ADMIN: %s разблокировал администратора %s", actor.Nick, target.Nick))
	s.redirectWithFlash(w, r, "/admin/admins", "ok", "Администратор "+target.Nick+" разблокирован.")
}
