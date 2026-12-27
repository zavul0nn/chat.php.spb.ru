package server

// This public chat feed is adapted from the original chat module "Вывод
// сообщений на Главную страницу" by Sergey_KNG / kenigs.info.

import (
	"context"
	"encoding/json"
	"html/template"
	"net/http"
	"strings"
	"time"
)

const talklogLimit = 20

type talklogRow struct {
	ID       int64
	TimeText string
	TimeFull string
	Room     string
	Kind     string
	Nick     string
	HTML     template.HTML
	IsAction bool
	IsBig    bool
}

type talklogAPIItem struct {
	ID       int64  `json:"id"`
	Time     string `json:"time"`
	TimeFull string `json:"time_full"`
	Room     string `json:"room,omitempty"`
	Kind     string `json:"kind"`
	Nick     string `json:"nick"`
	HTML     string `json:"html"`
}

func (s *Server) talklogRows(ctx context.Context, limit int) ([]talklogRow, error) {
	msgs, err := s.st.LastPublicMessages(ctx, limit)
	if err != nil {
		return nil, err
	}
	cfg := s.set.Get()
	defaultRoom := strings.TrimSpace(cfg.DefaultRoom)
	if defaultRoom == "" {
		defaultRoom = "main"
	}
	roomTitles := map[string]string{}
	if rooms, err := s.st.ListRooms(ctx); err == nil {
		for _, room := range rooms {
			roomTitles[room.Name] = room.Title
		}
	} else {
		s.log.Warn("talklog rooms", "err", err)
	}
	rows := make([]talklogRow, 0, len(msgs))
	for _, m := range msgs {
		var meta struct {
			HTML string `json:"html"`
		}
		_ = json.Unmarshal([]byte(m.MetaJSON), &meta)
		body := meta.HTML
		if body == "" {
			body = template.HTMLEscapeString(m.Text)
		}
		roomLabel := ""
		if m.Room != "" && m.Room != defaultRoom {
			roomLabel = roomTitles[m.Room]
			if roomLabel == "" {
				roomLabel = m.Room
			}
		}
		nick := m.FromNick
		if nick == "" {
			nick = "—"
		}
		created := time.Unix(m.CreatedAt, 0)
		rows = append(rows, talklogRow{
			ID:       m.ID,
			TimeText: created.Format("15:04:05"),
			TimeFull: created.Format("02.01.2006 15:04:05"),
			Room:     roomLabel,
			Kind:     m.Kind,
			Nick:     nick,
			HTML:     template.HTML(body),
			IsAction: m.Kind == "action",
			IsBig:    m.Kind == "big",
		})
	}
	return rows, nil
}

func (s *Server) handlePublicTalklog(w http.ResponseWriter, r *http.Request) {
	rows, err := s.talklogRows(r.Context(), talklogLimit)
	if err != nil {
		s.log.Warn("public talklog", "err", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "internal error"})
		return
	}
	items := make([]talklogAPIItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, talklogAPIItem{
			ID:       row.ID,
			Time:     row.TimeText,
			TimeFull: row.TimeFull,
			Room:     row.Room,
			Kind:     row.Kind,
			Nick:     row.Nick,
			HTML:     string(row.HTML),
		})
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"messages": items,
		"count":    len(items),
		"now":      time.Now().Unix(),
	})
}
