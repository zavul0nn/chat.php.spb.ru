package server

import (
	"net/http"
	"strings"
	"time"

	"chat.php.spb/internal/store"
)

type publicBanView struct {
	Nick      string
	Reason    string
	CreatedBy string
	ExpiresAt int64
	Remaining string
}

func publicBanNick(b store.Ban) string {
	nick := strings.TrimSpace(b.Nick)
	if nick == "" || nick == "*" {
		return "по маске"
	}
	return nick
}

func (s *Server) handleBanlist(w http.ResponseWriter, r *http.Request) {
	now := time.Now().Unix()
	bans, err := s.st.ListActiveBans(r.Context(), now)
	if err != nil {
		s.log.Warn("list public bans", "err", err)
	}
	rows := make([]publicBanView, 0, len(bans))
	for _, b := range bans {
		row := publicBanView{
			Nick: publicBanNick(b), Reason: b.Reason, CreatedBy: b.CreatedBy,
			ExpiresAt: b.ExpiresAt,
		}
		if b.ExpiresAt > 0 {
			row.Remaining = formatStatsDuration(b.ExpiresAt - now)
		}
		rows = append(rows, row)
	}
	s.render(w, r, http.StatusOK, "banlist", map[string]any{
		"Title": "Публичный банлист",
		"Bans":  rows,
	})
}
