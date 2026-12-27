package server

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"chat.php.spb/internal/store"
)

type statsRowView struct {
	Period          string
	Joins           int64
	RegisteredJoins int64
	Messages        int64
	PrivateMessages int64
	Bytes           int64
	OnlineSeconds   int64
	PeakOnline      int64
	Bans            int64
	Registrations   int64
	BytesText       string
	OnlineText      string
}

type statsUserRowView struct {
	Period          string
	Joins           int64
	Messages        int64
	PrivateMessages int64
	Bytes           int64
	OnlineSeconds   int64
	BytesText       string
	OnlineText      string
}

type statsJoinView struct {
	TimeText   string
	Nick       string
	Registered bool
	Access     int
	IP         string
	Host       string
	Room       string
	Result     string
	Reason     string
}

func formatStatsBytes(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d Б", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f КБ", float64(n)/1024)
	default:
		return fmt.Sprintf("%.2f МБ", float64(n)/(1024*1024))
	}
}

func formatStatsDuration(sec int64) string {
	if sec < 0 {
		sec = 0
	}
	h := sec / 3600
	m := (sec % 3600) / 60
	if h > 0 {
		return fmt.Sprintf("%d ч %d мин", h, m)
	}
	if m > 0 {
		return fmt.Sprintf("%d мин", m)
	}
	return fmt.Sprintf("%d с", sec)
}

func statsViewFromRow(r store.StatsRow) statsRowView {
	return statsRowView{
		Period: r.Period, Joins: r.Joins, RegisteredJoins: r.RegisteredJoins,
		Messages: r.Messages, PrivateMessages: r.PrivateMessages,
		Bytes: r.Bytes, OnlineSeconds: r.OnlineSeconds, PeakOnline: r.PeakOnline,
		Bans: r.Bans, Registrations: r.Registrations,
		BytesText: formatStatsBytes(r.Bytes), OnlineText: formatStatsDuration(r.OnlineSeconds),
	}
}

func statsUserViewFromRow(r store.UserStatsRow) statsUserRowView {
	return statsUserRowView{
		Period: r.Period, Joins: r.Joins, Messages: r.Messages,
		PrivateMessages: r.PrivateMessages, Bytes: r.Bytes,
		OnlineSeconds: r.OnlineSeconds,
		BytesText:     formatStatsBytes(r.Bytes), OnlineText: formatStatsDuration(r.OnlineSeconds),
	}
}

func totalsView(c map[string]int64) statsRowView {
	return statsRowView{
		Joins: c["joins"], RegisteredJoins: c["registered_joins"],
		Messages: c["messages"], PrivateMessages: c["private_messages"],
		Bytes: c["bytes"], OnlineSeconds: c["online_seconds"],
		PeakOnline: c["peak_online"], Bans: c["bans"],
		Registrations: c["registrations"],
		BytesText:     formatStatsBytes(c["bytes"]),
		OnlineText:    formatStatsDuration(c["online_seconds"]),
	}
}

func lastN[T any](in []T, n int) []T {
	if n > 0 && len(in) > n {
		return in[len(in)-n:]
	}
	return in
}

func (s *Server) handleAdminStats(w http.ResponseWriter, r *http.Request) {
	_, access, ok := s.requireRight(w, r, "adminview")
	if !ok {
		return
	}
	cfg := s.set.Get()
	ctx := r.Context()
	now := time.Now()
	counters, err := s.st.GetStatsCounters(ctx)
	if err != nil {
		s.log.Warn("read stats counters", "err", err)
	}

	dayFrom, monthFrom := statDisplayRange(now, cfg.StatDays, cfg.StatMonths)
	userDayFrom, userMonthFrom := statDisplayRange(now, cfg.UserStatDays, cfg.UserStatMonths)

	daily, err := s.st.ListStatsDaily(ctx, dayFrom)
	if err != nil {
		s.log.Warn("list daily stats", "err", err)
	}
	monthly, err := s.st.ListStatsMonthly(ctx, monthFrom)
	if err != nil {
		s.log.Warn("list monthly stats", "err", err)
	}
	dailyViews := make([]statsRowView, 0, len(daily))
	for _, row := range lastN(daily, 120) {
		dailyViews = append(dailyViews, statsViewFromRow(row))
	}
	monthlyViews := make([]statsRowView, 0, len(monthly))
	for _, row := range lastN(monthly, 60) {
		monthlyViews = append(monthlyViews, statsViewFromRow(row))
	}

	joins, joinTotal, err := s.st.ListJoinLog(ctx, "", 0, 30)
	if err != nil {
		s.log.Warn("list join log", "err", err)
	}
	joinViews := make([]statsJoinView, 0, len(joins))
	for _, j := range joins {
		joinViews = append(joinViews, statsJoinView{
			TimeText: time.Unix(j.CreatedAt, 0).Format("2006-01-02 15:04"),
			Nick:     j.Nick, Registered: j.Registered, Access: j.Access,
			IP: j.IP, Host: j.Host, Room: j.Room, Result: j.Result, Reason: j.Reason,
		})
	}

	userQuery := strings.TrimSpace(r.URL.Query().Get("user"))
	var statsUser *store.User
	var userTotal statsUserRowView
	var userDaily, userMonthly []statsUserRowView
	userNotFound := false
	if userQuery != "" {
		u, uerr := s.st.GetUserByNick(ctx, userQuery)
		if uerr != nil {
			userNotFound = true
		} else {
			statsUser = u
			tot, _ := s.st.GetUserTotals(ctx, u.ID)
			userTotal = statsUserViewFromRow(tot)
			ud, _ := s.st.ListUserStatsDaily(ctx, u.ID, userDayFrom)
			um, _ := s.st.ListUserStatsMonthly(ctx, u.ID, userMonthFrom)
			for _, row := range lastN(ud, 120) {
				userDaily = append(userDaily, statsUserViewFromRow(row))
			}
			for _, row := range lastN(um, 60) {
				userMonthly = append(userMonthly, statsUserViewFromRow(row))
			}
		}
	}

	peakAt := ""
	if ts := counters["peak_online_at"]; ts > 0 {
		peakAt = time.Unix(ts, 0).Format("2006-01-02 15:04")
	}
	s.render(w, r, http.StatusOK, "admin_stats", map[string]any{
		"Title": "Статистика", "AdminTab": "stats", "Access": access,
		"StatEnabled": cfg.StatEnabled, "StatDynamics": cfg.StatDynamics,
		"StatPersonal": cfg.StatPersonal,
		"Total":        totalsView(counters), "PeakAtText": peakAt,
		"Daily": dailyViews, "Monthly": monthlyViews,
		"RecentJoins": joinViews, "RecentJoinTotal": joinTotal,
		"ShowIP":    access >= cfg.AccessLevel("ip"),
		"CanReset":  s.stats != nil && access >= cfg.AccessLevel("delstat"),
		"UserQuery": userQuery, "StatsUser": statsUser,
		"UserNotFound": userNotFound, "UserTotal": userTotal,
		"UserDaily": userDaily, "UserMonthly": userMonthly,
	})
}

func statDisplayRange(now time.Time, days, months int) (string, string) {
	now = now.In(time.Local)
	dayFrom := ""
	monthFrom := ""
	if days > 0 {
		dayFrom = now.AddDate(0, 0, -(days - 1)).Format("2006-01-02")
	}
	if months > 0 {
		monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
		monthFrom = monthStart.AddDate(0, -(months - 1), 0).Format("2006-01")
	}
	return dayFrom, monthFrom
}

func (s *Server) handleAdminStatsReset(w http.ResponseWriter, r *http.Request) {
	actor, _, ok := s.requireRight(w, r, "delstat")
	if !ok {
		return
	}
	if s.stats == nil {
		s.redirectWithFlash(w, r, "/admin/stats", "error", "Статистика недоступна.")
		return
	}
	if err := s.stats.Reset(r.Context()); err != nil {
		s.log.Error("reset stats", "err", err)
		s.redirectWithFlash(w, r, "/admin/stats", "error", "Не удалось очистить статистику.")
		return
	}
	_ = s.st.InsertAdminLog(r.Context(), &store.AdminLogEntry{
		CreatedAt: time.Now().Unix(), AdminID: &actor.ID, AdminNick: actor.Nick,
		Action: "delstat", Target: "stats", Details: "Статистика очищена",
		IP: s.clientIP(r),
	})
	s.redirectWithFlash(w, r, "/admin/stats", "ok", "Статистика очищена.")
}
