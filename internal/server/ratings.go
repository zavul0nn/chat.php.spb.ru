package server

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type ratingRowView struct {
	Rank      int
	Nick      string
	Value     int64
	ValueText string
}

type ratingCategoryView struct {
	Key   string
	Label string
}

var ratingCategories = []ratingCategoryView{
	{Key: "time", Label: "Время в чате"},
	{Key: "all", Label: "Сообщения"},
	{Key: "priv", Label: "Личные сообщения"},
	{Key: "in", Label: "Входы в чат"},
}

var ratingLimits = []int{10, 50, 100}

func ratingValueText(category string, value int64) string {
	if category == "time" {
		return formatStatsDuration(value)
	}
	return fmt.Sprintf("%d", value)
}

func ratingColumnLabel(category string) string {
	switch category {
	case "time":
		return "Время онлайн"
	case "all":
		return "Сообщений"
	case "priv":
		return "Личных сообщений"
	case "in":
		return "Входов"
	default:
		return "Значение"
	}
}

func (s *Server) handleRatings(w http.ResponseWriter, r *http.Request) {
	cfg := s.set.Get()
	category := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("category")))
	validCategory := false
	for _, item := range ratingCategories {
		if item.Key == category {
			validCategory = true
			break
		}
	}
	if !validCategory {
		category = "time"
	}
	limit := 10
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil {
			for _, allowed := range ratingLimits {
				if n == allowed {
					limit = n
					break
				}
			}
		}
	}
	rows, err := s.st.TopUserRatings(r.Context(), category, limit)
	if err != nil {
		s.log.Warn("top user ratings", "category", category, "err", err)
		s.renderMessage(w, r, http.StatusInternalServerError, "Рейтинги", "Не удалось загрузить рейтинги.")
		return
	}
	views := make([]ratingRowView, 0, len(rows))
	for i, row := range rows {
		views = append(views, ratingRowView{
			Rank: i + 1, Nick: row.Nick, Value: row.Value,
			ValueText: ratingValueText(category, row.Value),
		})
	}
	s.render(w, r, http.StatusOK, "ratings", map[string]any{
		"Title":         "Рейтинги пользователей",
		"Category":      category,
		"CategoryLabel": ratingColumnLabel(category),
		"Categories":    ratingCategories,
		"Limits":        ratingLimits,
		"Limit":         limit,
		"Rows":          views,
		"PersonalOff":   !cfg.StatEnabled || !cfg.StatPersonal,
		"StatsEnabled":  cfg.StatEnabled,
		"GeneratedAt":   time.Now(),
	})
}
