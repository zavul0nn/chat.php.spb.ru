package server

import (
	"net/http"
	"strings"

	"chat.php.spb/internal/moderation"
)

const newsMaxRunes = 20000

func (s *Server) handleNews(w http.ResponseWriter, r *http.Request) {
	cfg := s.set.Get()
	newsHTML, _ := moderation.SanitizeTopic(cfg.NewsHTML, true)
	s.render(w, r, http.StatusOK, "news", map[string]any{
		"Title":    "Новости",
		"NewsHTML": rawHTML(newsHTML),
	})
}

func (s *Server) handleAdminNewsGet(w http.ResponseWriter, r *http.Request) {
	_, _, ok := s.requireRightOrOwner(w, r, "admin_chat")
	if !ok {
		return
	}
	cfg := s.set.Get()
	s.render(w, r, http.StatusOK, "admin_news", map[string]any{
		"Title":    "Новости",
		"AdminTab": "news",
		"NewsHTML": cfg.NewsHTML,
		"NewsMax":  newsMaxRunes,
	})
}

func (s *Server) handleAdminNewsPost(w http.ResponseWriter, r *http.Request) {
	actor, _, ok := s.requireRightOrOwner(w, r, "admin_chat")
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		s.redirectWithFlash(w, r, "/admin/news", "error", "Некорректная форма.")
		return
	}
	raw := strings.TrimSpace(r.PostFormValue("news_html"))
	if runeLen(raw) > newsMaxRunes {
		s.redirectWithFlash(w, r, "/admin/news", "error",
			"Новость слишком длинная (максимум 20000 символов).")
		return
	}
	newsHTML, _ := moderation.SanitizeTopic(raw, true)
	cfg := s.set.Clone()
	cfg.NewsHTML = newsHTML
	if err := s.set.Replace(r.Context(), cfg); err != nil {
		s.log.Error("save news", "err", err)
		s.redirectWithFlash(w, r, "/admin/news", "error", "Не удалось сохранить новости.")
		return
	}
	s.adminLogAction(r.Context(), actor, "newsedit", "news", "изменены новости", s.clientIP(r))
	s.redirectWithFlash(w, r, "/admin/news", "ok", "Новости сохранены.")
}
