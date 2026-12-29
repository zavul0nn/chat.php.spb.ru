package store

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
)

func TestUserMuteRoundTrip(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "mutes.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	ctx := context.Background()
	userID, err := st.CreateUser(ctx, &User{Nick: "Alice", PasswordHash: "x"})
	if err != nil {
		t.Fatal(err)
	}
	key := fmt.Sprintf("u:%d", userID)
	id := userID
	if err := st.SetMute(ctx, &UserMute{
		TargetKey: key, UserID: &id, Nick: "Alice",
		MutedUntil: 1700000100, MutedBy: "Mod", Reason: "спам",
	}); err != nil {
		t.Fatal(err)
	}
	until, err := st.GetMuteUntil(ctx, key)
	if err != nil || until != 1700000100 {
		t.Fatalf("mute until = %d, err=%v", until, err)
	}
	got, err := st.GetMute(ctx, key)
	if err != nil || got.Nick != "Alice" || got.MutedBy != "Mod" || got.Reason != "спам" {
		t.Fatalf("mute = %#v, err=%v", got, err)
	}
	if err := st.DeleteMute(ctx, key); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetMute(ctx, key); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted mute err = %v", err)
	}
	if err := st.DeleteMute(ctx, key); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second delete err = %v", err)
	}
	if err := st.SetMute(ctx, &UserMute{
		TargetKey: "g:guest", Nick: "Guest", MutedUntil: 1700000200,
	}); err != nil {
		t.Fatal(err)
	}
	if until, err := st.GetMuteUntil(ctx, "g:guest"); err != nil || until != 1700000200 {
		t.Fatalf("guest mute until = %d, err=%v", until, err)
	}
}
