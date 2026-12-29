package server

import (
	"net/http"
	"time"
)

func (s *Server) handleMyStats(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	if user == nil {
		s.redirectWithFlash(w, r, "/", "error", "Войдите, чтобы посмотреть личную статистику.")
		return
	}
	cfg := s.set.Get()
	ctx := r.Context()
	totals, err := s.st.GetUserTotals(ctx, user.ID)
	if err != nil {
		s.log.Warn("load my stats totals", "user", user.ID, "err", err)
		s.renderMessage(w, r, http.StatusInternalServerError, "Моя статистика", "Не удалось загрузить статистику.")
		return
	}
	dayFrom, monthFrom := statDisplayRange(time.Now(), cfg.UserStatDays, cfg.UserStatMonths)
	daily, err := s.st.ListUserStatsDaily(ctx, user.ID, dayFrom)
	if err != nil {
		s.log.Warn("load my daily stats", "user", user.ID, "err", err)
	}
	monthly, err := s.st.ListUserStatsMonthly(ctx, user.ID, monthFrom)
	if err != nil {
		s.log.Warn("load my monthly stats", "user", user.ID, "err", err)
	}
	dailyViews := make([]statsUserRowView, 0, len(daily))
	for _, row := range lastN(daily, 120) {
		dailyViews = append(dailyViews, statsUserViewFromRow(row))
	}
	monthlyViews := make([]statsUserRowView, 0, len(monthly))
	for _, row := range lastN(monthly, 60) {
		monthlyViews = append(monthlyViews, statsUserViewFromRow(row))
	}
	s.render(w, r, http.StatusOK, "my_stats", map[string]any{
		"Title":       "Моя статистика",
		"Total":       statsUserViewFromRow(totals),
		"Daily":       dailyViews,
		"Monthly":     monthlyViews,
		"StatEnabled": cfg.StatEnabled,
		"Personal":    cfg.StatPersonal,
	})
}
