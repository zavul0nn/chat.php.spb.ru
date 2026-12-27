package server

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"chat.php.spb/internal/store"
)

// handleLegacyPub implements the old public text API used by bots and widgets:
// /pub.php?c=list and /pub.php?c=last&nick=...
func (s *Server) handleLegacyPub(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	switch strings.TrimSpace(r.URL.Query().Get("c")) {
	case "list":
		_, _ = w.Write([]byte(strings.Join(s.hub.OnlineNicks(), "\n")))
	case "last":
		nick := strings.TrimSpace(r.URL.Query().Get("nick"))
		if nick == "" {
			_, _ = w.Write([]byte("0"))
			return
		}
		user, err := s.st.GetUserByNick(r.Context(), nick)
		if errors.Is(err, store.ErrNotFound) {
			_, _ = w.Write([]byte("0"))
			return
		}
		if err != nil {
			s.log.Warn("legacy pub last", "nick", nick, "err", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		if user.LastLoginAt == 0 {
			_, _ = w.Write([]byte("1"))
			return
		}
		onlineNick := ""
		for _, n := range s.hub.OnlineNicks() {
			if strings.EqualFold(n, user.Nick) {
				onlineNick = n
				break
			}
		}
		online := 0
		shownNick := user.Nick
		if onlineNick != "" {
			online = 1
			shownNick = onlineNick
		}
		at := time.Unix(user.LastLoginAt, 0).In(time.Local)
		_, _ = fmt.Fprintf(w, "2\n%d\n%s\n%d\n%d\n%s",
			user.LastLoginAt, at.Format("2006-01-02 15:04:05"),
			time.Now().Unix()-user.LastLoginAt, online, shownNick)
	}
}
