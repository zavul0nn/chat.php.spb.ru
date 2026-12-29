package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"chat.php.spb/internal/domain"
	"chat.php.spb/internal/moderation"
	"chat.php.spb/internal/store"
)

func (s *Server) handleChat(w http.ResponseWriter, r *http.Request) {
	cfg := s.set.Get()
	rs := currentSession(r)
	user := currentUser(r)
	if rs == nil || (user == nil && strings.TrimSpace(rs.Sess.Nick) == "") {
		s.redirectWithFlash(w, r, "/", "error", "Сначала войдите в чат.")
		return
	}
	nick := ""
	access := 0
	if user != nil {
		nick = user.Nick
		access = s.userAccess(user)
	} else {
		nick = rs.Sess.Nick
	}
	room := strings.TrimSpace(r.URL.Query().Get("room"))
	if room == "" {
		room = cfg.DefaultRoom
	}
	if room == "" {
		room = "main"
	}
	if _, err := s.st.GetRoom(r.Context(), room); err != nil {
		room = cfg.DefaultRoom
		if room == "" {
			room = "main"
		}
	}
	newsHTML, _ := moderation.SanitizeTopic(cfg.NewsHTML, true)
	s.render(w, r, http.StatusOK, "chat", map[string]any{
		"Title":           cfg.Title,
		"Page":            "chat",
		"Nick":            nick,
		"Access":          access,
		"Room":            room,
		"Holiday":         domain.HolidayForDate(time.Now()),
		"ServiceLinks":    parseServiceLinks(cfg.ServiceLinks),
		"ServiceCommands": parseServiceCommands(cfg.ServiceCommands, access),
		"NewsHTML":        rawHTML(newsHTML),
	})
}

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	rs := currentSession(r)
	if rs == nil {
		http.Error(w, "no session", http.StatusUnauthorized)
		return
	}
	user := currentUser(r)
	room := r.URL.Query().Get("room")
	s.hub.ServeWS(w, r, rs.Sess, user, s.clientIP(r), room)
}

func (s *Server) handleHelp(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusOK, "help", map[string]any{
		"Title": "Справка",
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) handlePublicOnline(w http.ResponseWriter, r *http.Request) {
	nicks := s.hub.OnlineNicks()
	writeJSON(w, http.StatusOK, map[string]any{
		"online": nicks,
		"count":  len(nicks),
		"now":    time.Now().Unix(),
	})
}

func (s *Server) handlePublicLast(w http.ResponseWriter, r *http.Request) {
	nick := strings.TrimSpace(r.URL.Query().Get("nick"))
	if nick == "" || len([]rune(nick)) > 100 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "nick is required"})
		return
	}
	user, err := s.st.GetUserByNick(r.Context(), nick)
	if err != nil {
		if err == store.ErrNotFound {
			writeJSON(w, http.StatusOK, map[string]any{"found": false, "code": 0})
			return
		}
		s.log.Warn("public last lookup", "err", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "internal error"})
		return
	}
	online := false
	for _, n := range s.hub.OnlineNicks() {
		if strings.EqualFold(n, user.Nick) {
			online = true
			break
		}
	}
	lastJoin := user.LastLoginAt
	code := 2
	if lastJoin == 0 {
		code = 1
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"found":         true,
		"code":          code,
		"last_join":     lastJoin,
		"last_join_iso": time.Unix(lastJoin, 0).Format("2006-01-02 15:04:05"),
		"seconds_ago":   time.Now().Unix() - lastJoin,
		"online":        online,
		"nick":          user.Nick,
	})
}
