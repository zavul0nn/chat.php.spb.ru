package store

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"
)

func newStatsTestStore(t *testing.T) *Store {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "stats.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func TestApplyStatsAccumulates(t *testing.T) {
	st := newStatsTestStore(t)
	ctx := context.Background()

	u1, err := st.CreateUser(ctx, &User{Nick: "alice", PasswordHash: "x"})
	if err != nil {
		t.Fatal(err)
	}
	u2, err := st.CreateUser(ctx, &User{Nick: "bob", PasswordHash: "x"})
	if err != nil {
		t.Fatal(err)
	}

	// Nothing has been flushed yet.
	if counters, err := st.GetStatsCounters(ctx); err != nil {
		t.Fatal(err)
	} else if len(counters) != 0 {
		t.Fatalf("counters before first flush = %v", counters)
	}

	first := StatsBatch{
		Daily: []StatsDelta{{
			Period: "2026-01-02", Joins: 2, RegisteredJoins: 1, Messages: 3,
			PrivateMessages: 1, Bytes: 100, OnlineSeconds: 60, PeakOnline: 5,
			Bans: 1, Registrations: 1,
		}},
		Monthly: []StatsDelta{{
			Period: "2026-01", Joins: 2, RegisteredJoins: 1, Messages: 3,
			PrivateMessages: 1, Bytes: 100, OnlineSeconds: 60, PeakOnline: 5,
			Bans: 1, Registrations: 1,
		}},
		UserDaily: []UserStatsDelta{
			{UserID: u1, Period: "2026-01-02", Joins: 1, Messages: 2,
				PrivateMessages: 1, Bytes: 70, OnlineSeconds: 30},
			{UserID: u2, Period: "2026-01-02", Joins: 1, Messages: 1,
				Bytes: 30, OnlineSeconds: 30},
			// A user deleted before the flush must not fail the batch.
			{UserID: 999999, Period: "2026-01-02", Joins: 1, Messages: 1},
		},
		UserMonthly: []UserStatsDelta{
			{UserID: u1, Period: "2026-01", Joins: 1, Messages: 2,
				PrivateMessages: 1, Bytes: 70, OnlineSeconds: 30},
		},
		Counters: StatsCountersDelta{
			Joins: 2, RegisteredJoins: 1, Messages: 3, PrivateMessages: 1,
			Bytes: 100, OnlineSeconds: 60, Bans: 1, Registrations: 1,
			PeakOnline: 5, PeakOnlineAt: 1700000000,
		},
	}
	if err := st.ApplyStats(ctx, first); err != nil {
		t.Fatalf("apply first batch: %v", err)
	}

	second := StatsBatch{
		Daily: []StatsDelta{{
			Period: "2026-01-02", Joins: 1, Messages: 1, Bytes: 5,
			PeakOnline: 4, Bans: 1,
		}},
		Monthly: []StatsDelta{{
			Period: "2026-01", Joins: 1, Messages: 1, Bytes: 5, PeakOnline: 4,
			Bans: 1,
		}},
		UserDaily: []UserStatsDelta{
			{UserID: u1, Period: "2026-01-02", Joins: 1, Messages: 1,
				Bytes: 5, OnlineSeconds: 5},
			{UserID: u2, Period: "2026-01-02", OnlineSeconds: 7},
		},
		Counters: StatsCountersDelta{
			Joins: 1, Messages: 1, Bytes: 5, Bans: 1,
			PeakOnline: 4, PeakOnlineAt: 1700000500,
		},
	}
	if err := st.ApplyStats(ctx, second); err != nil {
		t.Fatalf("apply second batch: %v", err)
	}

	counters, err := st.GetStatsCounters(ctx)
	if err != nil {
		t.Fatal(err)
	}
	wantCounters := map[string]int64{
		"joins": 3, "registered_joins": 1, "messages": 4, "private_messages": 1,
		"bytes": 105, "online_seconds": 60, "bans": 2, "registrations": 1,
		// The lower second peak must not replace the first one.
		"peak_online": 5, "peak_online_at": 1700000000,
	}
	if !reflect.DeepEqual(counters, wantCounters) {
		t.Fatalf("counters = %v, want %v", counters, wantCounters)
	}

	// A higher peak replaces both values.
	third := StatsBatch{
		Daily:   []StatsDelta{{Period: "2026-01-02", PeakOnline: 7}},
		Monthly: []StatsDelta{{Period: "2026-01", PeakOnline: 7}},
		Counters: StatsCountersDelta{
			PeakOnline: 7, PeakOnlineAt: 1700001000,
		},
	}
	if err := st.ApplyStats(ctx, third); err != nil {
		t.Fatalf("apply third batch: %v", err)
	}
	counters, err = st.GetStatsCounters(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if counters["peak_online"] != 7 || counters["peak_online_at"] != 1700001000 {
		t.Fatalf("peak counters = %d/%d, want 7/1700001000",
			counters["peak_online"], counters["peak_online_at"])
	}

	daily, err := st.ListStatsDaily(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	wantDaily := []StatsRow{{
		Period: "2026-01-02", Joins: 3, RegisteredJoins: 1, Messages: 4,
		PrivateMessages: 1, Bytes: 105, OnlineSeconds: 60, PeakOnline: 7,
		Bans: 2, Registrations: 1,
	}}
	if !reflect.DeepEqual(daily, wantDaily) {
		t.Fatalf("daily = %+v, want %+v", daily, wantDaily)
	}
	if none, err := st.ListStatsDaily(ctx, "2026-01-03"); err != nil {
		t.Fatal(err)
	} else if len(none) != 0 {
		t.Fatalf("daily from 2026-01-03 = %+v, want empty", none)
	}

	monthly, err := st.ListStatsMonthly(ctx, "2026-01")
	if err != nil {
		t.Fatal(err)
	}
	wantMonthly := []StatsRow{{
		Period: "2026-01", Joins: 3, RegisteredJoins: 1, Messages: 4,
		PrivateMessages: 1, Bytes: 105, OnlineSeconds: 60, PeakOnline: 7,
		Bans: 2, Registrations: 1,
	}}
	if !reflect.DeepEqual(monthly, wantMonthly) {
		t.Fatalf("monthly = %+v, want %+v", monthly, wantMonthly)
	}
	if none, err := st.ListStatsMonthly(ctx, "2026-02"); err != nil {
		t.Fatal(err)
	} else if len(none) != 0 {
		t.Fatalf("monthly from 2026-02 = %+v, want empty", none)
	}

	userDaily, err := st.ListUserStatsDaily(ctx, u1, "2026-01-01")
	if err != nil {
		t.Fatal(err)
	}
	wantUserDaily := []UserStatsRow{{
		Period: "2026-01-02", Joins: 2, Messages: 3, PrivateMessages: 1,
		Bytes: 75, OnlineSeconds: 35,
	}}
	if !reflect.DeepEqual(userDaily, wantUserDaily) {
		t.Fatalf("user daily = %+v, want %+v", userDaily, wantUserDaily)
	}
	userDaily2, err := st.ListUserStatsDaily(ctx, u2, "")
	if err != nil {
		t.Fatal(err)
	}
	wantUserDaily2 := []UserStatsRow{{
		Period: "2026-01-02", Joins: 1, Messages: 1, Bytes: 30,
		OnlineSeconds: 37,
	}}
	if !reflect.DeepEqual(userDaily2, wantUserDaily2) {
		t.Fatalf("user 2 daily = %+v, want %+v", userDaily2, wantUserDaily2)
	}

	userMonthly, err := st.ListUserStatsMonthly(ctx, u1, "")
	if err != nil {
		t.Fatal(err)
	}
	wantUserMonthly := []UserStatsRow{{
		Period: "2026-01", Joins: 1, Messages: 2, PrivateMessages: 1,
		Bytes: 70, OnlineSeconds: 30,
	}}
	if !reflect.DeepEqual(userMonthly, wantUserMonthly) {
		t.Fatalf("user monthly = %+v, want %+v", userMonthly, wantUserMonthly)
	}
	if none, err := st.ListUserStatsMonthly(ctx, u1, "2026-02"); err != nil {
		t.Fatal(err)
	} else if len(none) != 0 {
		t.Fatalf("user monthly from 2026-02 = %+v, want empty", none)
	}

	totals, err := st.GetUserTotals(ctx, u1)
	if err != nil {
		t.Fatal(err)
	}
	if want := (UserStatsRow{Joins: 1, Messages: 2, PrivateMessages: 1, Bytes: 70, OnlineSeconds: 30}); totals != want {
		t.Fatalf("totals = %+v, want %+v", totals, want)
	}
	if zero, err := st.GetUserTotals(ctx, u2); err != nil {
		t.Fatal(err)
	} else if zero != (UserStatsRow{}) {
		t.Fatalf("totals for user without monthly rows = %+v, want zero", zero)
	}

	if err := st.ClearStats(ctx); err != nil {
		t.Fatal(err)
	}
	if counters, err := st.GetStatsCounters(ctx); err != nil {
		t.Fatal(err)
	} else if len(counters) != 0 {
		t.Fatalf("counters after ClearStats = %v", counters)
	}
	if rows, err := st.ListStatsDaily(ctx, ""); err != nil {
		t.Fatal(err)
	} else if len(rows) != 0 {
		t.Fatalf("daily after ClearStats = %+v", rows)
	}
	if rows, err := st.ListStatsMonthly(ctx, ""); err != nil {
		t.Fatal(err)
	} else if len(rows) != 0 {
		t.Fatalf("monthly after ClearStats = %+v", rows)
	}
	if rows, err := st.ListUserStatsDaily(ctx, u1, ""); err != nil {
		t.Fatal(err)
	} else if len(rows) != 0 {
		t.Fatalf("user daily after ClearStats = %+v", rows)
	}
	if rows, err := st.ListUserStatsMonthly(ctx, u1, ""); err != nil {
		t.Fatal(err)
	} else if len(rows) != 0 {
		t.Fatalf("user monthly after ClearStats = %+v", rows)
	}
}

func TestPruneStats(t *testing.T) {
	st := newStatsTestStore(t)
	ctx := context.Background()
	u1, err := st.CreateUser(ctx, &User{Nick: "alice", PasswordHash: "x"})
	if err != nil {
		t.Fatal(err)
	}

	batch := StatsBatch{
		Daily: []StatsDelta{
			{Period: "2026-01-01", Joins: 1},
			{Period: "2026-01-02", Joins: 1},
			{Period: "2026-01-03", Joins: 1},
		},
		Monthly: []StatsDelta{
			{Period: "2025-11", Joins: 1},
			{Period: "2025-12", Joins: 1},
			{Period: "2026-01", Joins: 1},
		},
		UserDaily: []UserStatsDelta{
			{UserID: u1, Period: "2026-01-01", Joins: 1},
			{UserID: u1, Period: "2026-01-02", Joins: 1},
			{UserID: u1, Period: "2026-01-03", Joins: 1},
		},
		UserMonthly: []UserStatsDelta{
			{UserID: u1, Period: "2025-11", Joins: 1},
			{UserID: u1, Period: "2025-12", Joins: 1},
			{UserID: u1, Period: "2026-01", Joins: 1},
		},
	}
	if err := st.ApplyStats(ctx, batch); err != nil {
		t.Fatal(err)
	}

	// Empty boundaries prune nothing.
	if err := st.PruneStats(ctx, "", "", "", ""); err != nil {
		t.Fatal(err)
	}
	dailyPeriods := func() []string {
		t.Helper()
		rows, err := st.ListStatsDaily(ctx, "")
		if err != nil {
			t.Fatal(err)
		}
		out := make([]string, 0, len(rows))
		for _, r := range rows {
			out = append(out, r.Period)
		}
		return out
	}
	monthlyPeriods := func() []string {
		t.Helper()
		rows, err := st.ListStatsMonthly(ctx, "")
		if err != nil {
			t.Fatal(err)
		}
		out := make([]string, 0, len(rows))
		for _, r := range rows {
			out = append(out, r.Period)
		}
		return out
	}
	userDailyPeriods := func() []string {
		t.Helper()
		rows, err := st.ListUserStatsDaily(ctx, u1, "")
		if err != nil {
			t.Fatal(err)
		}
		out := make([]string, 0, len(rows))
		for _, r := range rows {
			out = append(out, r.Period)
		}
		return out
	}
	userMonthlyPeriods := func() []string {
		t.Helper()
		rows, err := st.ListUserStatsMonthly(ctx, u1, "")
		if err != nil {
			t.Fatal(err)
		}
		out := make([]string, 0, len(rows))
		for _, r := range rows {
			out = append(out, r.Period)
		}
		return out
	}
	if got := dailyPeriods(); len(got) != 3 {
		t.Fatalf("daily after empty prune = %v", got)
	}

	if err := st.PruneStats(ctx, "2026-01-02", "2026-01", "2026-01-03", "2025-12"); err != nil {
		t.Fatal(err)
	}
	if got, want := dailyPeriods(), []string{"2026-01-02", "2026-01-03"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("daily after prune = %v, want %v", got, want)
	}
	if got, want := monthlyPeriods(), []string{"2026-01"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("monthly after prune = %v, want %v", got, want)
	}
	if got, want := userDailyPeriods(), []string{"2026-01-03"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("user daily after prune = %v, want %v", got, want)
	}
	if got, want := userMonthlyPeriods(), []string{"2025-12", "2026-01"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("user monthly after prune = %v, want %v", got, want)
	}
}
