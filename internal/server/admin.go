package server

import (
	"net/http"

	"chat.php.spb/internal/store"
)

func (s *Server) requireAuth(w http.ResponseWriter, r *http.Request) (*store.User, bool) {
	user := currentUser(r)
	if user == nil {
		s.redirectWithFlash(w, r, "/", "error", "Войдите, чтобы открыть эту страницу.")
		return nil, false
	}
	return user, true
}

func (s *Server) requireRight(w http.ResponseWriter, r *http.Request, right string) (*store.User, int, bool) {
	user, ok := s.requireAuth(w, r)
	if !ok {
		return nil, 0, false
	}
	cfg := s.set.Get()
	access := s.userAccess(user)
	if access < cfg.AccessLevel(right) {
		s.renderMessage(w, r, http.StatusForbidden, "Доступ запрещён", "Недостаточно прав для этого раздела.")
		return nil, 0, false
	}
	return user, access, true
}

func (s *Server) registerAdminRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /admin", s.handleAdminDashboard)

	mux.HandleFunc("GET /admin/users", s.handleAdminUsersList)
	mux.HandleFunc("GET /admin/users/{id}", s.handleAdminUserGet)
	mux.HandleFunc("POST /admin/users/{id}/profile", s.handleAdminUserProfilePost)
	mux.HandleFunc("POST /admin/users/{id}/good", s.handleAdminUserGoodPost)
	mux.HandleFunc("POST /admin/users/{id}/password", s.handleAdminUserPasswordPost)
	mux.HandleFunc("POST /admin/users/{id}/delete", s.handleAdminUserDeletePost)
	mux.HandleFunc("GET /admin/users/{id}/settings", s.handleAdminUserSettingsGet)
	mux.HandleFunc("POST /admin/users/{id}/settings", s.handleAdminUserSettingsPost)
	mux.HandleFunc("POST /admin/users/{id}/settings/events", s.handleAdminUserEventsPost)
	mux.HandleFunc("POST /admin/users/{id}/settings/ignores/add", s.handleAdminUserIgnoreAddPost)
	mux.HandleFunc("POST /admin/users/{id}/settings/ignores/remove", s.handleAdminUserIgnoreRemovePost)

	mux.HandleFunc("GET /admin/bans", s.handleAdminBansGet)
	mux.HandleFunc("POST /admin/bans", s.handleAdminBanAddPost)
	mux.HandleFunc("POST /admin/bans/{id}/delete", s.handleAdminBanDeletePost)

	mux.HandleFunc("GET /admin/admins", s.handleAdminAdminsGet)
	mux.HandleFunc("POST /admin/admins/promote", s.handleAdminAdminPromotePost)
	mux.HandleFunc("POST /admin/admins/{id}", s.handleAdminAdminUpdatePost)
	mux.HandleFunc("POST /admin/admins/{id}/block", s.handleAdminAdminBlockPost)
	mux.HandleFunc("POST /admin/admins/{id}/unblock", s.handleAdminAdminUnblockPost)

	mux.HandleFunc("GET /admin/rights", s.handleAdminRightsGet)
	mux.HandleFunc("POST /admin/rights", s.handleAdminRightsPost)

	mux.HandleFunc("GET /admin/log", s.handleAdminLogGet)
	mux.HandleFunc("GET /admin/stats", s.handleAdminStats)
	mux.HandleFunc("POST /admin/stats/reset", s.handleAdminStatsReset)

	mux.HandleFunc("GET /admin/settings", s.handleAdminSettingsGet)
	mux.HandleFunc("POST /admin/settings", s.handleAdminSettingsPost)
	mux.HandleFunc("POST /admin/settings/detectors", s.handleAdminSettingsDetectorsPost)
	mux.HandleFunc("POST /admin/settings/detectors/flood/add", s.handleAdminFloodAddRulePost)
	mux.HandleFunc("POST /admin/settings/detectors/flood/remove", s.handleAdminFloodRemoveRulePost)
	mux.HandleFunc("POST /admin/settings/events", s.handleAdminSettingsEventsPost)

	mux.HandleFunc("GET /admin/rooms", s.handleAdminRoomsGet)
	mux.HandleFunc("POST /admin/rooms", s.handleAdminRoomCreatePost)
	mux.HandleFunc("POST /admin/rooms/{name}", s.handleAdminRoomUpdatePost)
	mux.HandleFunc("POST /admin/rooms/{name}/delete", s.handleAdminRoomDeletePost)
}

func (s *Server) handleAdminDashboard(w http.ResponseWriter, r *http.Request) {
	_, access, ok := s.requireRight(w, r, "admin")
	if !ok {
		return
	}
	cfg := s.set.Get()
	count, err := s.st.CountUsers(r.Context())
	if err != nil {
		s.log.Warn("count users", "err", err)
	}
	online := s.hub.OnlineSnapshot()
	s.render(w, r, http.StatusOK, "admin", map[string]any{
		"Title":       "Админка",
		"AdminTab":    "dashboard",
		"Access":      access,
		"Online":      online,
		"UserCount":   count,
		"ShowIP":      access >= cfg.AccessLevel("ip"),
		"OnlineCount": len(online),
	})
}
