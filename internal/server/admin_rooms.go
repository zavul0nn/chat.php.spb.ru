package server

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"chat.php.spb/internal/moderation"
	"chat.php.spb/internal/store"
)

type adminRoomRow struct {
	store.Room
	Online             int
	IsDefault          bool
	Protected          bool
	DescriptionPreview string
	TopicPreview       string
	EditURL            string
}

type adminRoomEditView struct {
	store.Room
	OnlineNicks []string
	IsDefault   bool
	Protected   bool
	CanRename   bool
	CanDelete   bool
	ActionURL   string
}

func normalizeRoomName(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

// validRoomName enforces the same ASCII subset the chat uses for room names.
// Room names are always lower-case because the hub lower-cases them when a
// client switches rooms.
func validRoomName(name string) bool {
	if len(name) < 1 || len(name) > 32 {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_' || c == '-' {
			continue
		}
		return false
	}
	return true
}

// roomIsProtected reports whether a room may not be renamed or deleted. "main"
// is the seeded room and settings.DefaultRoom is the room new visitors land in;
// deleting either can leave the chat without a valid default.
func roomIsProtected(name, defaultRoom string) bool {
	if strings.EqualFold(name, "main") {
		return true
	}
	return defaultRoom != "" && strings.EqualFold(name, defaultRoom)
}

// findRoom looks a room up case-insensitively. The hub lower-cases room names,
// while older databases may still contain mixed-case names, so matching the
// list is safer than a direct GetRoom.
func (s *Server) findRoom(ctx context.Context, raw string) (*store.Room, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, store.ErrNotFound
	}
	rooms, err := s.st.ListRooms(ctx)
	if err != nil {
		return nil, err
	}
	for i := range rooms {
		if strings.EqualFold(rooms[i].Name, raw) {
			room := rooms[i]
			return &room, nil
		}
	}
	return nil, store.ErrNotFound
}

func (s *Server) roomNameTaken(ctx context.Context, name, except string) (bool, error) {
	rooms, err := s.st.ListRooms(ctx)
	if err != nil {
		return false, err
	}
	for i := range rooms {
		if except != "" && strings.EqualFold(rooms[i].Name, except) {
			continue
		}
		if strings.EqualFold(rooms[i].Name, name) {
			return true, nil
		}
	}
	return false, nil
}

func (s *Server) roomOnlineNicks(name string) []string {
	if s.hub == nil {
		return nil
	}
	var nicks []string
	for _, u := range s.hub.OnlineSnapshot() {
		if strings.EqualFold(u.Room, name) {
			nicks = append(nicks, u.Nick)
		}
	}
	sort.Strings(nicks)
	return nicks
}

func roomNicksText(nicks []string) string {
	if len(nicks) == 0 {
		return ""
	}
	return clipRunes(strings.Join(nicks, ", "), 200)
}

func (s *Server) handleAdminRoomsGet(w http.ResponseWriter, r *http.Request) {
	_, access, ok := s.requireRightOrOwner(w, r, "admin_chat")
	if !ok {
		return
	}
	cfg := s.set.Get()
	rooms, err := s.st.ListRooms(r.Context())
	if err != nil {
		s.log.Warn("list rooms", "err", err)
		s.renderMessage(w, r, http.StatusInternalServerError, "Ошибка", "Не удалось загрузить список комнат.")
		return
	}
	onlineCounts := map[string]int{}
	if s.hub != nil {
		for _, u := range s.hub.OnlineSnapshot() {
			onlineCounts[strings.ToLower(u.Room)]++
		}
	}
	rows := make([]adminRoomRow, 0, len(rooms))
	for i := range rooms {
		room := rooms[i]
		rows = append(rows, adminRoomRow{
			Room:               room,
			Online:             onlineCounts[strings.ToLower(room.Name)],
			IsDefault:          strings.EqualFold(room.Name, cfg.DefaultRoom),
			Protected:          roomIsProtected(room.Name, cfg.DefaultRoom),
			DescriptionPreview: clipRunes(room.Description, 120),
			TopicPreview:       clipRunes(room.TopicText, 80),
			EditURL:            "/admin/rooms?edit=" + url.QueryEscape(room.Name),
		})
	}
	var edit *adminRoomEditView
	if raw := strings.TrimSpace(r.URL.Query().Get("edit")); raw != "" {
		room, err := s.findRoom(r.Context(), raw)
		if err != nil {
			if !errors.Is(err, store.ErrNotFound) {
				s.log.Warn("find room for edit", "room", raw, "err", err)
			}
			s.redirectWithFlash(w, r, "/admin/rooms", "error", "Комната не найдена.")
			return
		}
		nicks := s.roomOnlineNicks(room.Name)
		protected := roomIsProtected(room.Name, cfg.DefaultRoom)
		edit = &adminRoomEditView{
			Room:        *room,
			OnlineNicks: nicks,
			IsDefault:   strings.EqualFold(room.Name, cfg.DefaultRoom),
			Protected:   protected,
			CanRename:   !protected && len(nicks) == 0,
			CanDelete:   !protected && len(nicks) == 0,
			ActionURL:   "/admin/rooms/" + url.PathEscape(room.Name),
		}
	}
	s.render(w, r, http.StatusOK, "admin_rooms", map[string]any{
		"Title":       "Комнаты",
		"AdminTab":    "rooms",
		"Access":      access,
		"Rooms":       rows,
		"DefaultRoom": cfg.DefaultRoom,
		"RoomCount":   len(rows),
		"Edit":        edit,
	})
}

func (s *Server) handleAdminRoomCreatePost(w http.ResponseWriter, r *http.Request) {
	actor, _, ok := s.requireRightOrOwner(w, r, "admin_chat")
	if !ok {
		return
	}
	_ = r.ParseForm()
	b := &adminSettingsBinder{r: r}
	rawName := b.text("Имя комнаты", "name", true, 32)
	title := b.text("Название комнаты", "title", true, 200)
	description := b.text("Описание комнаты", "description", false, 2000)
	persistent := b.checked("persistent")
	sortOrder := b.int("Порядок сортировки", "sort_order", -1000000, 1000000)
	if err := b.err(); err != nil {
		s.redirectWithFlash(w, r, "/admin/rooms", "error", err.Error())
		return
	}
	name := normalizeRoomName(rawName)
	if !validRoomName(name) {
		s.redirectWithFlash(w, r, "/admin/rooms", "error",
			"Недопустимое имя комнаты: нужно от 1 до 32 символов латиницы, цифр, «_» или «-».")
		return
	}
	taken, err := s.roomNameTaken(r.Context(), name, "")
	if err != nil {
		s.log.Warn("check room name", "name", name, "err", err)
		s.redirectWithFlash(w, r, "/admin/rooms", "error", "Не удалось проверить имя комнаты.")
		return
	}
	if taken {
		s.redirectWithFlash(w, r, "/admin/rooms", "error", "Комната с именем «"+name+"» уже существует.")
		return
	}
	room := &store.Room{
		Name: name, Title: title, Description: description,
		Persistent: persistent, SortOrder: sortOrder,
	}
	if err := s.st.CreateRoom(r.Context(), room); err != nil {
		s.log.Error("create room", "name", name, "err", err)
		s.redirectWithFlash(w, r, "/admin/rooms", "error", "Не удалось создать комнату: возможно, имя уже занято.")
		return
	}
	s.adminLogAction(r.Context(), actor, "room_create", name, "комната создана; название: "+title, s.clientIP(r))
	s.redirectWithFlash(w, r, "/admin/rooms?edit="+url.QueryEscape(name), "ok", "Комната «"+name+"» создана.")
}

func (s *Server) handleAdminRoomUpdatePost(w http.ResponseWriter, r *http.Request) {
	actor, _, ok := s.requireRightOrOwner(w, r, "admin_chat")
	if !ok {
		return
	}
	_ = r.ParseForm()
	room, err := s.findRoom(r.Context(), r.PathValue("name"))
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			s.log.Warn("find room for update", "name", r.PathValue("name"), "err", err)
		}
		s.redirectWithFlash(w, r, "/admin/rooms", "error", "Комната не найдена.")
		return
	}
	cfg := s.set.Get()
	b := &adminSettingsBinder{r: r}
	title := b.text("Название комнаты", "title", true, 200)
	description := b.text("Описание комнаты", "description", false, 2000)
	persistent := b.checked("persistent")
	sortOrder := b.int("Порядок сортировки", "sort_order", -1000000, 1000000)
	if err := b.err(); err != nil {
		s.redirectWithFlash(w, r, "/admin/rooms?edit="+url.QueryEscape(room.Name), "error", err.Error())
		return
	}
	topicChanged := false
	topicHTML, topicText := "", ""
	if values, present := r.PostForm["topic"]; present {
		input := strings.TrimSpace(values[0])
		if input != strings.TrimSpace(room.TopicText) {
			topicChanged = true
			topicHTML, topicText = moderation.SanitizeTopic(input, false)
			if input != "" && topicHTML == "" {
				s.redirectWithFlash(w, r, "/admin/rooms?edit="+url.QueryEscape(room.Name), "error",
					"Некорректный топик комнаты.")
				return
			}
		}
	}

	editURL := "/admin/rooms?edit=" + url.QueryEscape(room.Name)
	newNameRaw := strings.TrimSpace(r.PostFormValue("new_name"))
	renameTo := ""
	if newNameRaw != "" {
		renameTo = normalizeRoomName(newNameRaw)
		if !validRoomName(renameTo) {
			s.redirectWithFlash(w, r, editURL, "error",
				"Недопустимое новое имя комнаты: нужно от 1 до 32 символов латиницы, цифр, «_» или «-».")
			return
		}
		if renameTo == room.Name {
			renameTo = ""
		} else {
			if roomIsProtected(room.Name, cfg.DefaultRoom) {
				s.redirectWithFlash(w, r, editURL, "error",
					"Нельзя переименовать комнату по умолчанию или main.")
				return
			}
			nicks := s.roomOnlineNicks(room.Name)
			if len(nicks) > 0 {
				s.redirectWithFlash(w, r, editURL, "error",
					"Нельзя переименовать комнату: в ней онлайн "+roomNicksText(nicks)+".")
				return
			}
			if r.PostFormValue("rename_confirm") == "" {
				s.redirectWithFlash(w, r, editURL, "error", "Подтвердите переименование комнаты.")
				return
			}
			taken, err := s.roomNameTaken(r.Context(), renameTo, room.Name)
			if err != nil {
				s.log.Warn("check new room name", "name", renameTo, "err", err)
				s.redirectWithFlash(w, r, editURL, "error", "Не удалось проверить новое имя комнаты.")
				return
			}
			if taken {
				s.redirectWithFlash(w, r, editURL, "error",
					"Комната с именем «"+renameTo+"» уже существует.")
				return
			}
		}
	}

	updated := *room
	updated.Title = title
	updated.Description = description
	updated.Persistent = persistent
	updated.SortOrder = sortOrder
	changed := make([]string, 0, 5)
	if updated.Title != room.Title {
		changed = append(changed, "название")
	}
	if updated.Description != room.Description {
		changed = append(changed, "описание")
	}
	if updated.Persistent != room.Persistent {
		changed = append(changed, "постоянная")
	}
	if updated.SortOrder != room.SortOrder {
		changed = append(changed, "порядок")
	}
	if err := s.st.UpdateRoom(r.Context(), &updated); err != nil {
		s.log.Error("update room", "name", room.Name, "err", err)
		s.redirectWithFlash(w, r, editURL, "error", "Не удалось сохранить комнату.")
		return
	}
	if renameTo != "" {
		if err := s.st.RenameRoom(r.Context(), room.Name, renameTo); err != nil {
			s.log.Error("rename room", "from", room.Name, "to", renameTo, "err", err)
			s.redirectWithFlash(w, r, editURL, "error",
				"Параметры комнаты сохранены, но переименовать её не удалось.")
			return
		}
		changed = append(changed, "имя: "+room.Name+" → "+renameTo)
		updated.Name = renameTo
	}
	if topicChanged {
		if err := s.st.UpdateRoomTopic(r.Context(), updated.Name, topicHTML, topicText,
			actor.Nick, time.Now().Unix()); err != nil {
			s.log.Error("update room topic", "name", updated.Name, "err", err)
			s.redirectWithFlash(w, r, editURL, "error",
				"Комната сохранена, но топик обновить не удалось.")
			return
		}
		changed = append(changed, "топик")
		if s.hub != nil {
			s.hub.PushTopic(updated.Name)
		}
	}
	details := "без изменений"
	if len(changed) > 0 {
		details = "изменено: " + strings.Join(changed, ", ")
	}
	s.adminLogAction(r.Context(), actor, "room_update", updated.Name, details, s.clientIP(r))
	flash := "Комната сохранена."
	if renameTo != "" {
		flash = "Комната переименована в «" + renameTo + "» и сохранена."
	}
	s.redirectWithFlash(w, r, "/admin/rooms?edit="+url.QueryEscape(updated.Name), "ok", flash)
}

func (s *Server) handleAdminRoomDeletePost(w http.ResponseWriter, r *http.Request) {
	actor, _, ok := s.requireRightOrOwner(w, r, "admin_chat")
	if !ok {
		return
	}
	_ = r.ParseForm()
	room, err := s.findRoom(r.Context(), r.PathValue("name"))
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			s.log.Warn("find room for delete", "name", r.PathValue("name"), "err", err)
		}
		s.redirectWithFlash(w, r, "/admin/rooms", "error", "Комната не найдена.")
		return
	}
	cfg := s.set.Get()
	editURL := "/admin/rooms?edit=" + url.QueryEscape(room.Name)
	if roomIsProtected(room.Name, cfg.DefaultRoom) {
		message := "Нельзя удалить основную комнату main."
		if strings.EqualFold(room.Name, cfg.DefaultRoom) {
			message = "Нельзя удалить комнату по умолчанию."
		}
		s.redirectWithFlash(w, r, editURL, "error", message)
		return
	}
	nicks := s.roomOnlineNicks(room.Name)
	if len(nicks) > 0 {
		s.redirectWithFlash(w, r, editURL, "error",
			"Нельзя удалить комнату: в ней онлайн "+roomNicksText(nicks)+".")
		return
	}
	if r.PostFormValue("confirm") == "" {
		s.redirectWithFlash(w, r, editURL, "error", "Подтвердите удаление комнаты.")
		return
	}
	if err := s.st.DeleteRoom(r.Context(), room.Name); err != nil {
		s.log.Error("delete room", "name", room.Name, "err", err)
		s.redirectWithFlash(w, r, editURL, "error", "Не удалось удалить комнату.")
		return
	}
	s.adminLogAction(r.Context(), actor, "room_delete", room.Name,
		"комната удалена вместе с историей сообщений", s.clientIP(r))
	s.redirectWithFlash(w, r, "/admin/rooms", "ok", "Комната «"+room.Name+"» удалена.")
}
