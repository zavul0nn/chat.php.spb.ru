package server

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"chat.php.spb/internal/store"
)

const profileViewHistoryDays = 7

func (s *Server) recordProfileView(ctx context.Context, r *http.Request, targetID int64) {
	viewer := currentUser(r)
	rs := currentSession(r)
	if viewer != nil && viewer.ID == targetID {
		return
	}
	var key, nick string
	var viewerID *int64
	if viewer != nil {
		key = "u:" + strconv.FormatInt(viewer.ID, 10)
		nick = viewer.Nick
		id := viewer.ID
		viewerID = &id
	} else if rs != nil && rs.Sess != nil {
		key = "g:" + rs.Sess.ID
		nick = strings.TrimSpace(rs.Sess.Nick)
	} else {
		return
	}
	if nick == "" {
		nick = "Гость"
	}
	if err := s.st.RecordProfileView(ctx, targetID, key, viewerID, nick, time.Now().Unix()); err != nil {
		s.log.Warn("record profile view", "target", targetID, "err", err)
	}
}

func (s *Server) loadProfileViews(ctx context.Context, targetID int64) ([]store.ProfileView, int64, int) {
	since := time.Now().Add(-profileViewHistoryDays * 24 * time.Hour).Unix()
	viewers, err := s.st.ListProfileViewers(ctx, targetID, since, 25)
	if err != nil {
		s.log.Warn("list profile viewers", "target", targetID, "err", err)
	}
	totalViews, unique, err := s.st.ProfileViewStats(ctx, targetID)
	if err != nil {
		s.log.Warn("profile view stats", "target", targetID, "err", err)
	}
	return viewers, totalViews, unique
}
