package server

import (
	"net/http"
	"strings"

	"chat.php.spb/internal/moderation"
)

const rulesMaxRunes = 20000

func (s *Server) handleRules(w http.ResponseWriter, r *http.Request) {
	cfg := s.set.Get()
	rulesHTML, _ := moderation.SanitizeTopic(cfg.RulesHTML, true)
	s.render(w, r, http.StatusOK, "rules", map[string]any{
		"Title":     "Правила чата",
		"RulesHTML": rawHTML(rulesHTML),
	})
}

func (s *Server) handleAdminRulesGet(w http.ResponseWriter, r *http.Request) {
	_, _, ok := s.requireRightOrOwner(w, r, "admin_chat")
	if !ok {
		return
	}
	cfg := s.set.Get()
	s.render(w, r, http.StatusOK, "admin_rules", map[string]any{
		"Title":     "Правила чата",
		"AdminTab":  "rules",
		"RulesHTML": cfg.RulesHTML,
		"RulesMax":  rulesMaxRunes,
	})
}

func (s *Server) handleAdminRulesPost(w http.ResponseWriter, r *http.Request) {
	actor, _, ok := s.requireRightOrOwner(w, r, "admin_chat")
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		s.redirectWithFlash(w, r, "/admin/rules", "error", "Некорректная форма.")
		return
	}
	raw := strings.TrimSpace(r.PostFormValue("rules_html"))
	if runeLen(raw) > rulesMaxRunes {
		s.redirectWithFlash(w, r, "/admin/rules", "error",
			"Правила слишком длинные (максимум 20000 символов).")
		return
	}
	rulesHTML, _ := moderation.SanitizeTopic(raw, true)
	cfg := s.set.Clone()
	cfg.RulesHTML = rulesHTML
	if err := s.set.Replace(r.Context(), cfg); err != nil {
		s.log.Error("save rules", "err", err)
		s.redirectWithFlash(w, r, "/admin/rules", "error", "Не удалось сохранить правила.")
		return
	}
	s.adminLogAction(r.Context(), actor, "rulesedit", "rules", "изменены правила", s.clientIP(r))
	s.redirectWithFlash(w, r, "/admin/rules", "ok", "Правила сохранены.")
}
