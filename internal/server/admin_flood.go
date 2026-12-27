package server

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"chat.php.spb/internal/settings"
)

func (s *Server) handleAdminFloodAddRulePost(w http.ResponseWriter, r *http.Request) {
	actor, _, ok := s.requireOwner(w, r)
	if !ok {
		return
	}
	cfg := s.set.Clone()
	if len(cfg.Flood.Rules) >= adminMaxFloodRules {
		s.redirectWithFlash(w, r, "/admin/settings#detectors", "error",
			fmt.Sprintf("Нельзя добавить больше %d правил флуда.", adminMaxFloodRules))
		return
	}
	var rule settings.FloodRule
	if n := len(cfg.Flood.Rules); n > 0 {
		rule = cfg.Flood.Rules[n-1]
	} else if defaults := settings.Defaults(); len(defaults.Flood.Rules) > 0 {
		rule = defaults.Flood.Rules[0]
	}
	cfg.Flood.Rules = append(cfg.Flood.Rules, rule)
	if err := s.set.Replace(r.Context(), cfg); err != nil {
		s.log.Error("add flood rule", "err", err)
		s.redirectWithFlash(w, r, "/admin/settings#detectors", "error", "Не удалось добавить правило флуда.")
		return
	}
	s.adminLogAction(r.Context(), actor, "settings", "детекторы", "флуд: добавлено правило", s.clientIP(r))
	s.redirectWithFlash(w, r, "/admin/settings#detectors", "ok", "Правило флуда добавлено. Настройте его и сохраните детекторы.")
}

func (s *Server) handleAdminFloodRemoveRulePost(w http.ResponseWriter, r *http.Request) {
	actor, _, ok := s.requireOwner(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	raw := strings.TrimSpace(r.PostFormValue("index"))
	idx, err := strconv.Atoi(raw)
	cfg := s.set.Clone()
	if err != nil || idx < 0 || idx >= len(cfg.Flood.Rules) {
		s.redirectWithFlash(w, r, "/admin/settings#detectors", "error", "Правило флуда не найдено.")
		return
	}
	cfg.Flood.Rules = append(cfg.Flood.Rules[:idx], cfg.Flood.Rules[idx+1:]...)
	if err := s.set.Replace(r.Context(), cfg); err != nil {
		s.log.Error("remove flood rule", "err", err)
		s.redirectWithFlash(w, r, "/admin/settings#detectors", "error", "Не удалось удалить правило флуда.")
		return
	}
	s.adminLogAction(r.Context(), actor, "settings", "детекторы",
		fmt.Sprintf("флуд: удалено правило #%d", idx+1), s.clientIP(r))
	s.redirectWithFlash(w, r, "/admin/settings#detectors", "ok", "Правило флуда удалено.")
}
