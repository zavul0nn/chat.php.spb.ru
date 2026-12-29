package server

import "net/http"

func (s *Server) handleAdminPrivateGet(w http.ResponseWriter, r *http.Request) {
	actor, _, ok := s.requireRightOrOwner(w, r, "viewprivate")
	if !ok {
		return
	}
	online, viewing := 0, false
	if s.hub != nil {
		online, viewing = s.hub.PrivateViewerState(actor.ID)
	}
	s.render(w, r, http.StatusOK, "admin_private", map[string]any{
		"Title":    "Приваты",
		"AdminTab": "private",
		"Online":   online,
		"Viewing":  viewing,
	})
}

func (s *Server) handleAdminPrivateToggle(w http.ResponseWriter, r *http.Request) {
	actor, _, ok := s.requireRightOrOwner(w, r, "viewprivate")
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		s.redirectWithFlash(w, r, "/admin/private", "error", "Некорректная форма.")
		return
	}
	on := r.PostFormValue("state") == "on"
	count := 0
	if s.hub != nil {
		count = s.hub.SetPrivateViewer(actor.ID, on)
	}
	if count == 0 {
		s.redirectWithFlash(w, r, "/admin/private", "error",
			"Откройте чат в этом браузере, затем включите просмотр.")
		return
	}
	state := "включил"
	action := "vprivon"
	flash := "Просмотр личных сообщений включён."
	if !on {
		state = "выключил"
		action = "vprivoff"
		flash = "Просмотр личных сообщений выключен."
	}
	s.adminLogAction(r.Context(), actor, action, "", "просмотр личных сообщений: "+state, s.clientIP(r))
	s.notifyStaff("viewprivate", "PRIVATE: "+actor.Nick+" "+state+" чтение приватов")
	s.redirectWithFlash(w, r, "/admin/private", "ok", flash)
}
