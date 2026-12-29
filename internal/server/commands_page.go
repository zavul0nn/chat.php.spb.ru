package server

import "net/http"

func (s *Server) handleCommands(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusOK, "commands", map[string]any{
		"Title": "Дополнительные команды",
	})
}
