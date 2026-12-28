package chat

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"chat.php.spb/internal/domain"
	"chat.php.spb/internal/store"
)

// PublishMusic posts a player message from the administrator to every room.
// Each user gets their room's copy; the message is stored in every room's
// history just like a normal line.
func (h *Hub) PublishMusic(ctx context.Context, admin *store.User, track *store.MusicTrack) error {
	if h == nil || admin == nil || track == nil {
		return errors.New("invalid music publication")
	}
	h.mu.Lock()
	defer h.mu.Unlock()

	cfg := h.cfg.Get()
	rooms, err := h.st.ListRooms(ctx)
	if err != nil {
		return err
	}
	roomNames := make([]string, 0, len(rooms))
	seen := map[string]bool{}
	for _, room := range rooms {
		if room.Name != "" && !seen[room.Name] {
			seen[room.Name] = true
			roomNames = append(roomNames, room.Name)
		}
	}
	adminPresence := h.findPresenceByNickLocked(admin.Nick)
	if adminPresence != nil && adminPresence.Room != "" && !seen[adminPresence.Room] {
		seen[adminPresence.Room] = true
		roomNames = append(roomNames, adminPresence.Room)
	}
	if len(roomNames) == 0 {
		fallback := strings.TrimSpace(cfg.DefaultRoom)
		if fallback == "" {
			fallback = "main"
		}
		roomNames = append(roomNames, fallback)
	}

	var nickStyle, textStyle domain.Style
	sex := 0
	if adminPresence != nil {
		nickStyle = adminPresence.Settings.NickStyle
		textStyle = adminPresence.Settings.TextStyle
		sex = adminPresence.Sex
	} else {
		settings := domain.LoadUserSettings(admin.SettingsJSON, cfg)
		nickStyle = settings.NickStyle
		textStyle = settings.TextStyle
		sex = domain.LoadProfile(admin.ProfileJSON).Sex
	}
	title := strings.TrimSpace(track.Title)
	if title == "" {
		title = "Без названия"
	}
	artist := strings.TrimSpace(track.Artist)
	text := "♪ " + title
	if artist != "" {
		text += " — " + artist
	}
	meta := messageMeta{
		NickStyle:   nickStyle,
		TextStyle:   textStyle,
		GraphicNick: "",
		Sex:         sex,
		Auth:        true,
		Music: &MusicView{
			TrackID: track.ID,
			Title:   title,
			Artist:  artist,
			Section: track.SectionName,
		},
	}
	if adminPresence != nil {
		meta.GraphicNick = adminPresence.GraphicNick
	}
	metaJSON, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	now := time.Now().Unix()
	adminID := admin.ID
	messages := make([]*store.Message, 0, len(roomNames))
	for _, room := range roomNames {
		messages = append(messages, &store.Message{
			Room:      room,
			Kind:      "music",
			FromID:    &adminID,
			FromNick:  admin.Nick,
			Text:      text,
			MetaJSON:  string(metaJSON),
			CreatedAt: now,
		})
	}
	if err := h.st.InsertMessages(ctx, messages); err != nil {
		return err
	}
	payloads := make(map[string][]byte, len(messages))
	for _, m := range messages {
		payload, err := json.Marshal(map[string]any{
			"type": "message", "message": messageViewFromStored(*m, false),
		})
		if err != nil {
			continue
		}
		payloads[m.Room] = payload
	}
	for _, p := range h.presences {
		if p.client == nil {
			continue
		}
		if payload, ok := payloads[p.Room]; ok {
			p.client.enqueue(payload)
		}
	}
	return nil
}
