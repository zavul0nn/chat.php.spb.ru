package chat

import "strconv"

// GraphicNickURL is the public URL of a user's uploaded graphic nick. The
// version query is cache-busting only; the media route serves the current file.
func GraphicNickURL(userID, updatedAt int64) string {
	base := "/media/nick/" + strconv.FormatInt(userID, 10)
	if updatedAt > 0 {
		return base + "?v=" + strconv.FormatInt(updatedAt, 10)
	}
	return base
}

// SetGraphicNick updates the live presence of a user after an upload or
// deletion. Existing chat lines keep their stored picture; new lines and the
// online list use the new URL.
func (h *Hub) SetGraphicNick(userID int64, url string) {
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	rooms := map[string]bool{}
	for _, p := range h.presences {
		if p.Auth && p.UserID != nil && *p.UserID == userID {
			p.GraphicNick = url
			rooms[p.Room] = true
		}
	}
	cfg := h.cfg.Get()
	for room := range rooms {
		h.broadcastUsersLocked(room, cfg)
	}
}
