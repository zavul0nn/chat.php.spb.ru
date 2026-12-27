package stats

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"chat.php.spb/internal/settings"
	"chat.php.spb/internal/store"
)

type statsTestEnv struct {
	m      *Manager
	st     *store.Store
	set    *settings.Manager
	u1, u2 int64
}

func newStatsTestEnv(t *testing.T) *statsTestEnv {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "stats.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	ctx := context.Background()
	set, err := settings.NewManager(ctx, st)
	if err != nil {
		t.Fatal(err)
	}
	u1, err := st.CreateUser(ctx, &store.User{Nick: "alice", PasswordHash: "x"})
	if err != nil {
		t.Fatal(err)
	}
	u2, err := st.CreateUser(ctx, &store.User{Nick: "bob", PasswordHash: "x"})
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return &statsTestEnv{m: New(st, set, logger), st: st, set: set, u1: u1, u2: u2}
}

func TestRecordAndFlush(t *testing.T) {
	env := newStatsTestEnv(t)
	ctx := context.Background()
	// Fixed dates in the past must survive until the assertions: disable
	// retention for this test.
	cfg := env.set.Clone()
	cfg.StatDays, cfg.StatMonths, cfg.UserStatDays, cfg.UserStatMonths = 0, 0, 0, 0
	if err := env.set.Replace(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 3, 10, 12, 0, 0, 0, time.Local)
	peakAt := day.Add(5 * time.Minute)

	env.m.RecordJoin(day, true, &env.u1)
	env.m.RecordJoin(day.Add(time.Hour), true, &env.u1)
	env.m.RecordJoin(day, false, nil)
	env.m.RecordMessage(day, false, 10, &env.u1, true)
	env.m.RecordMessage(day, true, 5, &env.u1, true)
	env.m.RecordMessage(day, false, 3, &env.u2, true)
	// registered=false means: count globally, but not for this user.
	env.m.RecordMessage(day, false, 2, &env.u2, false)
	env.m.RecordBan(day)
	env.m.RecordRegistration(day)
	env.m.AddOnlineSeconds(day, &env.u1, true, 30)
	env.m.AddOnlineSeconds(day, &env.u2, true, 8)
	env.m.AddOnlineSeconds(day, nil, false, 4)
	env.m.SetPeakOnline(day, 7)
	env.m.SetPeakOnline(peakAt, 9)
	env.m.SetPeakOnline(peakAt.Add(time.Minute), 8)
	// Ignored inputs.
	env.m.SetPeakOnline(day, 0)
	env.m.AddOnlineSeconds(day, &env.u1, true, 0)
	env.m.AddOnlineSeconds(day, &env.u1, true, -5)

	if err := env.m.Flush(ctx); err != nil {
		t.Fatal(err)
	}

	counters, err := env.st.GetStatsCounters(ctx)
	if err != nil {
		t.Fatal(err)
	}
	wantCounters := map[string]int64{
		"joins": 3, "registered_joins": 2, "messages": 3,
		"private_messages": 1, "bytes": 20, "online_seconds": 42,
		"bans": 1, "registrations": 1, "peak_online": 9,
		"peak_online_at": peakAt.Unix(),
	}
	if !reflect.DeepEqual(counters, wantCounters) {
		t.Fatalf("counters = %v, want %v", counters, wantCounters)
	}

	wantDaily := []store.StatsRow{{
		Period: "2026-03-10", Joins: 3, RegisteredJoins: 2, Messages: 3,
		PrivateMessages: 1, Bytes: 20, OnlineSeconds: 42, PeakOnline: 9,
		Bans: 1, Registrations: 1,
	}}
	if got, err := env.st.ListStatsDaily(ctx, ""); err != nil {
		t.Fatal(err)
	} else if !reflect.DeepEqual(got, wantDaily) {
		t.Fatalf("daily = %+v, want %+v", got, wantDaily)
	}
	wantMonthly := []store.StatsRow{{
		Period: "2026-03", Joins: 3, RegisteredJoins: 2, Messages: 3,
		PrivateMessages: 1, Bytes: 20, OnlineSeconds: 42, PeakOnline: 9,
		Bans: 1, Registrations: 1,
	}}
	if got, err := env.st.ListStatsMonthly(ctx, ""); err != nil {
		t.Fatal(err)
	} else if !reflect.DeepEqual(got, wantMonthly) {
		t.Fatalf("monthly = %+v, want %+v", got, wantMonthly)
	}

	wantUserDaily1 := []store.UserStatsRow{{
		Period: "2026-03-10", Joins: 2, Messages: 1, PrivateMessages: 1,
		Bytes: 15, OnlineSeconds: 30,
	}}
	if got, err := env.st.ListUserStatsDaily(ctx, env.u1, ""); err != nil {
		t.Fatal(err)
	} else if !reflect.DeepEqual(got, wantUserDaily1) {
		t.Fatalf("user 1 daily = %+v, want %+v", got, wantUserDaily1)
	}
	wantUserDaily2 := []store.UserStatsRow{{
		Period: "2026-03-10", Messages: 1, Bytes: 3, OnlineSeconds: 8,
	}}
	if got, err := env.st.ListUserStatsDaily(ctx, env.u2, ""); err != nil {
		t.Fatal(err)
	} else if !reflect.DeepEqual(got, wantUserDaily2) {
		t.Fatalf("user 2 daily = %+v, want %+v", got, wantUserDaily2)
	}
	wantUserMonthly1 := []store.UserStatsRow{{
		Period: "2026-03", Joins: 2, Messages: 1, PrivateMessages: 1,
		Bytes: 15, OnlineSeconds: 30,
	}}
	if got, err := env.st.ListUserStatsMonthly(ctx, env.u1, ""); err != nil {
		t.Fatal(err)
	} else if !reflect.DeepEqual(got, wantUserMonthly1) {
		t.Fatalf("user 1 monthly = %+v, want %+v", got, wantUserMonthly1)
	}
	totals, err := env.st.GetUserTotals(ctx, env.u1)
	if err != nil {
		t.Fatal(err)
	}
	if want := (store.UserStatsRow{Joins: 2, Messages: 1, PrivateMessages: 1, Bytes: 15, OnlineSeconds: 30}); totals != want {
		t.Fatalf("totals = %+v, want %+v", totals, want)
	}

	// A second flush accumulates into the same periods.
	env.m.RecordJoin(day, true, &env.u1)
	if err := env.m.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	if got, want := mustCounter(t, env.st, "joins"), int64(4); got != want {
		t.Fatalf("joins after second flush = %d, want %d", got, want)
	}
	daily, err := env.st.ListStatsDaily(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(daily) != 1 || daily[0].Joins != 4 || daily[0].RegisteredJoins != 3 {
		t.Fatalf("daily after second flush = %+v", daily)
	}
}

func mustCounter(t *testing.T, st *store.Store, key string) int64 {
	t.Helper()
	counters, err := st.GetStatsCounters(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return counters[key]
}

func TestSettingsGating(t *testing.T) {
	env := newStatsTestEnv(t)
	ctx := context.Background()
	now := time.Now()

	replace := func(mutate func(*settings.Settings)) {
		t.Helper()
		s := env.set.Clone()
		mutate(&s)
		if err := env.set.Replace(ctx, s); err != nil {
			t.Fatal(err)
		}
	}
	recordAll := func() {
		env.m.RecordJoin(now, true, &env.u1)
		env.m.RecordMessage(now, false, 4, &env.u1, true)
		env.m.RecordMessage(now, true, 2, &env.u1, true)
		env.m.RecordBan(now)
		env.m.RecordRegistration(now)
		env.m.AddOnlineSeconds(now, &env.u1, true, 5)
		env.m.SetPeakOnline(now, 3)
	}

	// StatEnabled=false switches off all collection.
	replace(func(s *settings.Settings) { s.StatEnabled = false })
	recordAll()
	if err := env.m.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	if counters, err := env.st.GetStatsCounters(ctx); err != nil {
		t.Fatal(err)
	} else if len(counters) != 0 {
		t.Fatalf("counters written while master switch is off: %v", counters)
	}
	if rows, err := env.st.ListStatsDaily(ctx, ""); err != nil {
		t.Fatal(err)
	} else if len(rows) != 0 {
		t.Fatalf("daily written while master switch is off: %+v", rows)
	}
	if rows, err := env.st.ListStatsMonthly(ctx, ""); err != nil {
		t.Fatal(err)
	} else if len(rows) != 0 {
		t.Fatalf("monthly written while master switch is off: %+v", rows)
	}
	if rows, err := env.st.ListUserStatsDaily(ctx, env.u1, ""); err != nil {
		t.Fatal(err)
	} else if len(rows) != 0 {
		t.Fatalf("user daily written while master switch is off: %+v", rows)
	}
	if rows, err := env.st.ListUserStatsMonthly(ctx, env.u1, ""); err != nil {
		t.Fatal(err)
	} else if len(rows) != 0 {
		t.Fatalf("user monthly written while master switch is off: %+v", rows)
	}

	// StatDynamics=false keeps global counters and personal rows but writes no
	// stats_daily/stats_monthly.
	replace(func(s *settings.Settings) {
		s.StatEnabled, s.StatDynamics, s.StatPersonal = true, false, true
	})
	recordAll()
	if err := env.m.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	wantCounters := map[string]int64{
		"joins": 1, "registered_joins": 1, "messages": 1,
		"private_messages": 1, "bytes": 6, "online_seconds": 5,
		"bans": 1, "registrations": 1, "peak_online": 3,
		"peak_online_at": now.Unix(),
	}
	if counters, err := env.st.GetStatsCounters(ctx); err != nil {
		t.Fatal(err)
	} else if !reflect.DeepEqual(counters, wantCounters) {
		t.Fatalf("counters with dynamics off = %v, want %v", counters, wantCounters)
	}
	if rows, err := env.st.ListStatsDaily(ctx, ""); err != nil {
		t.Fatal(err)
	} else if len(rows) != 0 {
		t.Fatalf("daily written with dynamics off: %+v", rows)
	}
	if rows, err := env.st.ListStatsMonthly(ctx, ""); err != nil {
		t.Fatal(err)
	} else if len(rows) != 0 {
		t.Fatalf("monthly written with dynamics off: %+v", rows)
	}
	userDaily, err := env.st.ListUserStatsDaily(ctx, env.u1, "")
	if err != nil {
		t.Fatal(err)
	}
	if want := []store.UserStatsRow{{
		Period: now.Local().Format("2006-01-02"), Joins: 1, Messages: 1,
		PrivateMessages: 1, Bytes: 6, OnlineSeconds: 5,
	}}; !reflect.DeepEqual(userDaily, want) {
		t.Fatalf("user daily with dynamics off = %+v, want %+v", userDaily, want)
	}
	userMonthly, err := env.st.ListUserStatsMonthly(ctx, env.u1, "")
	if err != nil {
		t.Fatal(err)
	}
	if want := []store.UserStatsRow{{
		Period: now.Local().Format("2006-01"), Joins: 1, Messages: 1,
		PrivateMessages: 1, Bytes: 6, OnlineSeconds: 5,
	}}; !reflect.DeepEqual(userMonthly, want) {
		t.Fatalf("user monthly with dynamics off = %+v, want %+v", userMonthly, want)
	}

	// StatPersonal=false: global stats are written, personal rows are not.
	if err := env.st.ClearStats(ctx); err != nil {
		t.Fatal(err)
	}
	replace(func(s *settings.Settings) {
		s.StatEnabled, s.StatDynamics, s.StatPersonal = true, true, false
	})
	recordAll()
	if err := env.m.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	if got := mustCounter(t, env.st, "joins"); got != 1 {
		t.Fatalf("joins with personal off = %d, want 1", got)
	}
	if rows, err := env.st.ListStatsDaily(ctx, ""); err != nil {
		t.Fatal(err)
	} else if len(rows) != 1 {
		t.Fatalf("daily with personal off = %+v, want 1 row", rows)
	}
	if rows, err := env.st.ListUserStatsDaily(ctx, env.u1, ""); err != nil {
		t.Fatal(err)
	} else if len(rows) != 0 {
		t.Fatalf("user daily written with personal off: %+v", rows)
	}
	if rows, err := env.st.ListUserStatsMonthly(ctx, env.u1, ""); err != nil {
		t.Fatal(err)
	} else if len(rows) != 0 {
		t.Fatalf("user monthly written with personal off: %+v", rows)
	}
}

func TestReset(t *testing.T) {
	env := newStatsTestEnv(t)
	ctx := context.Background()
	now := time.Now()

	env.m.RecordJoin(now, true, &env.u1)
	if err := env.m.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	if got := mustCounter(t, env.st, "joins"); got != 1 {
		t.Fatalf("joins before reset = %d, want 1", got)
	}

	// A pending event must not survive the reset.
	env.m.RecordBan(now)
	if err := env.m.Reset(ctx); err != nil {
		t.Fatal(err)
	}
	if counters, err := env.st.GetStatsCounters(ctx); err != nil {
		t.Fatal(err)
	} else if len(counters) != 0 {
		t.Fatalf("counters after reset = %v, want empty", counters)
	}
	if rows, err := env.st.ListUserStatsDaily(ctx, env.u1, ""); err != nil {
		t.Fatal(err)
	} else if len(rows) != 0 {
		t.Fatalf("user daily after reset = %+v, want empty", rows)
	}

	// New events after the reset are still recorded and flushed.
	env.m.RecordRegistration(now)
	if err := env.m.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	counters, err := env.st.GetStatsCounters(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if counters["registrations"] != 1 || counters["joins"] != 0 || counters["bans"] != 0 {
		t.Fatalf("counters after post-reset event = %v", counters)
	}
}

func TestRetention(t *testing.T) {
	env := newStatsTestEnv(t)
	ctx := context.Background()

	cfg := env.set.Clone()
	cfg.StatDays = 2
	cfg.StatMonths = 2
	cfg.UserStatDays = 2
	cfg.UserStatMonths = 2
	cfg.JoinHistorySize = 2
	cfg.BanHistorySize = 2
	if err := env.set.Replace(ctx, cfg); err != nil {
		t.Fatal(err)
	}

	now := time.Now()
	today := localNoon(now)
	monthStart := firstOfMonth(now)
	prevMonth := monthStart.AddDate(0, -1, 0)
	oldMonth := monthStart.AddDate(0, -2, 0)

	env.m.RecordJoin(today, true, &env.u1)
	env.m.RecordJoin(today.AddDate(0, 0, -1), true, &env.u1)
	env.m.RecordJoin(today.AddDate(0, 0, -2), true, &env.u1)
	env.m.RecordBan(today)
	env.m.RecordBan(prevMonth)
	env.m.RecordBan(oldMonth)
	env.m.AddOnlineSeconds(today, &env.u1, true, 10)
	env.m.AddOnlineSeconds(today.AddDate(0, 0, -1), &env.u1, true, 10)
	env.m.AddOnlineSeconds(today.AddDate(0, 0, -2), &env.u1, true, 10)
	env.m.AddOnlineSeconds(prevMonth, &env.u1, true, 20)
	env.m.AddOnlineSeconds(oldMonth, &env.u1, true, 20)

	for i := 0; i < 3; i++ {
		if err := env.st.InsertJoinRecord(ctx, &store.JoinRecord{Nick: "alice", Result: "ok"}); err != nil {
			t.Fatal(err)
		}
		if err := env.st.InsertJoinRecord(ctx, &store.JoinRecord{Nick: "alice", Result: "ban"}); err != nil {
			t.Fatal(err)
		}
	}

	if err := env.m.Flush(ctx); err != nil {
		t.Fatal(err)
	}

	yesterday := today.AddDate(0, 0, -1)
	if got, err := env.st.ListStatsDaily(ctx, ""); err != nil {
		t.Fatal(err)
	} else if len(got) != 2 || got[0].Period != yesterday.Format(dayLayout) ||
		got[1].Period != today.Format(dayLayout) {
		t.Fatalf("daily after retention = %+v, want only %s and %s",
			got, yesterday.Format(dayLayout), today.Format(dayLayout))
	}
	if got, err := env.st.ListStatsMonthly(ctx, ""); err != nil {
		t.Fatal(err)
	} else {
		periods := make([]string, 0, len(got))
		for _, r := range got {
			periods = append(periods, r.Period)
		}
		want := []string{prevMonth.Format(monthLayout), monthStart.Format(monthLayout)}
		if !reflect.DeepEqual(periods, want) {
			t.Fatalf("monthly after retention = %v, want %v", periods, want)
		}
	}
	if got, err := env.st.ListUserStatsDaily(ctx, env.u1, ""); err != nil {
		t.Fatal(err)
	} else if len(got) != 2 || got[0].Period != yesterday.Format(dayLayout) ||
		got[1].Period != today.Format(dayLayout) {
		t.Fatalf("user daily after retention = %+v, want only yesterday and today", got)
	}
	if got, err := env.st.ListUserStatsMonthly(ctx, env.u1, ""); err != nil {
		t.Fatal(err)
	} else {
		periods := make([]string, 0, len(got))
		for _, r := range got {
			periods = append(periods, r.Period)
		}
		want := []string{prevMonth.Format(monthLayout), monthStart.Format(monthLayout)}
		if !reflect.DeepEqual(periods, want) {
			t.Fatalf("user monthly after retention = %v, want %v", periods, want)
		}
	}

	// Join history is pruned with JoinHistorySize/BanHistorySize.
	if _, total, err := env.st.ListJoinLog(ctx, "", 0, 100); err != nil {
		t.Fatal(err)
	} else if total != 4 {
		t.Fatalf("join log total = %d, want 4", total)
	}
	if _, ok, err := env.st.ListJoinLog(ctx, "ok", 0, 100); err != nil {
		t.Fatal(err)
	} else if ok != 2 {
		t.Fatalf("ok join records = %d, want 2", ok)
	}
	if _, failed, err := env.st.ListJoinLog(ctx, "failed", 0, 100); err != nil {
		t.Fatal(err)
	} else if failed != 2 {
		t.Fatalf("failed join records = %d, want 2", failed)
	}

	// Global counters are totals and are not affected by retention.
	if got := mustCounter(t, env.st, "joins"); got != 3 {
		t.Fatalf("joins counter after retention = %d, want 3", got)
	}
	if got := mustCounter(t, env.st, "bans"); got != 3 {
		t.Fatalf("bans counter after retention = %d, want 3", got)
	}
	if got := mustCounter(t, env.st, "online_seconds"); got != 70 {
		t.Fatalf("online_seconds counter after retention = %d, want 70", got)
	}
}

func TestRetentionBoundaries(t *testing.T) {
	now := time.Date(2026, 3, 15, 10, 0, 0, 0, time.Local)
	cfg := &settings.Settings{
		StatDays: 3, StatMonths: 2, UserStatDays: 1, UserStatMonths: 1,
	}
	minDay, minMonth, minUserDay, minUserMonth := retentionBoundaries(now, cfg)
	want := [4]string{"2026-03-13", "2026-02", "2026-03-15", "2026-03"}
	got := [4]string{minDay, minMonth, minUserDay, minUserMonth}
	if got != want {
		t.Fatalf("boundaries = %v, want %v", got, want)
	}

	// Month boundary crosses the year.
	now = time.Date(2026, 1, 15, 10, 0, 0, 0, time.Local)
	cfg = &settings.Settings{StatMonths: 3}
	_, minMonth, _, _ = retentionBoundaries(now, cfg)
	if minMonth != "2025-11" {
		t.Fatalf("minMonth across year = %q, want 2025-11", minMonth)
	}

	// Zero disables pruning for every table.
	minDay, minMonth, minUserDay, minUserMonth = retentionBoundaries(now, &settings.Settings{})
	if minDay != "" || minMonth != "" || minUserDay != "" || minUserMonth != "" {
		t.Fatalf("zero retention boundaries = %q %q %q %q, want empty",
			minDay, minMonth, minUserDay, minUserMonth)
	}
}

func TestRecordUsesLocalDay(t *testing.T) {
	env := newStatsTestEnv(t)
	ctx := context.Background()
	cfg := env.set.Clone()
	cfg.StatDays, cfg.StatMonths, cfg.UserStatDays, cfg.UserStatMonths = 0, 0, 0, 0
	if err := env.set.Replace(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	// This instant has a different date in most non-UTC local zones.
	ts := time.Date(2026, 3, 10, 23, 30, 0, 0, time.UTC)
	env.m.RecordJoin(ts, false, nil)
	if err := env.m.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	rows, err := env.st.ListStatsDaily(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("daily = %+v, want 1 row", rows)
	}
	if want := ts.Local().Format(dayLayout); rows[0].Period != want {
		t.Fatalf("daily period = %q, want local day %q", rows[0].Period, want)
	}
}

func TestStartFlushesAndStops(t *testing.T) {
	env := newStatsTestEnv(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	env.m.interval = 10 * time.Millisecond
	done := make(chan struct{})
	go func() {
		env.m.Start(ctx)
		close(done)
	}()

	env.m.RecordJoin(time.Now(), true, &env.u1)
	deadline := time.Now().Add(3 * time.Second)
	for {
		if mustCounter(t, env.st, "joins") == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("periodic flush did not persist the join")
		}
		time.Sleep(5 * time.Millisecond)
	}

	// The final flush on shutdown must persist what is still in memory.
	env.m.RecordBan(time.Now())
	cancel()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("Start did not return after context cancellation")
	}
	if got := mustCounter(t, env.st, "bans"); got != 1 {
		t.Fatalf("bans after shutdown flush = %d, want 1", got)
	}
}

func localNoon(t time.Time) time.Time {
	t = t.In(time.Local)
	return time.Date(t.Year(), t.Month(), t.Day(), 12, 0, 0, 0, time.Local)
}

func firstOfMonth(t time.Time) time.Time {
	t = t.In(time.Local)
	return time.Date(t.Year(), t.Month(), 1, 12, 0, 0, 0, time.Local)
}
