package store

import (
	"context"
	"path/filepath"
	"testing"
)

func TestTopUserRatings(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "ratings.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ctx := context.Background()
	alice, err := st.CreateUser(ctx, &User{Nick: "Alice", PasswordHash: "x"})
	if err != nil {
		t.Fatal(err)
	}
	bob, err := st.CreateUser(ctx, &User{Nick: "Bob", PasswordHash: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateUser(ctx, &User{Nick: "NoStats", PasswordHash: "x"}); err != nil {
		t.Fatal(err)
	}
	if err := st.ApplyStats(ctx, StatsBatch{
		UserMonthly: []UserStatsDelta{
			{UserID: alice, Period: "2026-01", Joins: 3, Messages: 10,
				PrivateMessages: 2, OnlineSeconds: 300},
			{UserID: alice, Period: "2025-12", Joins: 1, Messages: 5,
				PrivateMessages: 3, OnlineSeconds: 100},
			{UserID: bob, Period: "2026-01", Joins: 1, Messages: 20,
				PrivateMessages: 1, OnlineSeconds: 50},
		},
	}); err != nil {
		t.Fatal(err)
	}

	all, err := st.TopUserRatings(ctx, "all", 10)
	if err != nil || len(all) != 2 || all[0].Nick != "Bob" || all[0].Value != 20 ||
		all[1].Nick != "Alice" || all[1].Value != 15 {
		t.Fatalf("all ratings = %#v, err=%v", all, err)
	}
	timeRatings, err := st.TopUserRatings(ctx, "time", 10)
	if err != nil || len(timeRatings) != 2 || timeRatings[0].Nick != "Alice" ||
		timeRatings[0].Value != 400 {
		t.Fatalf("time ratings = %#v, err=%v", timeRatings, err)
	}
	priv, err := st.TopUserRatings(ctx, "priv", 10)
	if err != nil || len(priv) != 2 || priv[0].Nick != "Alice" || priv[0].Value != 5 {
		t.Fatalf("private ratings = %#v, err=%v", priv, err)
	}
	top1, err := st.TopUserRatings(ctx, "in", 1)
	if err != nil || len(top1) != 1 || top1[0].Nick != "Alice" || top1[0].Value != 4 {
		t.Fatalf("top one join = %#v, err=%v", top1, err)
	}
	if _, err := st.TopUserRatings(ctx, "bogus", 10); err == nil {
		t.Fatal("unknown rating metric accepted")
	}
}
