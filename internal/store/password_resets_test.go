package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

func openResetTestStore(t *testing.T) *Store {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "reset.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func TestPasswordResetFlow(t *testing.T) {
	ctx := context.Background()
	st := openResetTestStore(t)
	id, err := st.CreateUser(ctx, &User{Nick: "Alice", Email: "Alice@Example.com", PasswordHash: "x"})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	u, err := st.FindUserByEmail(ctx, "alice@example.com")
	if err != nil {
		t.Fatalf("find by email: %v", err)
	}
	if u.ID != id || u.Nick != "Alice" {
		t.Fatalf("unexpected user: %+v", u)
	}
	if _, err := st.FindUserByEmail(ctx, "nobody@example.com"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing email error = %v, want ErrNotFound", err)
	}

	rec := &PasswordReset{TokenHash: "hash-one", UserID: id, CreatedAt: 100, ExpiresAt: 200, IP: "127.0.0.1"}
	if err := st.CreatePasswordReset(ctx, rec); err != nil {
		t.Fatalf("create reset: %v", err)
	}
	got, err := st.GetPasswordReset(ctx, "hash-one")
	if err != nil {
		t.Fatalf("get reset: %v", err)
	}
	if got.UserID != id || got.UsedAt != 0 || got.ExpiresAt != 200 {
		t.Fatalf("unexpected reset: %+v", got)
	}
	uid, ok, err := st.ConsumePasswordReset(ctx, "hash-one", 150)
	if err != nil || !ok || uid != id {
		t.Fatalf("first consume = (%d, %v, %v), want (%d, true, nil)", uid, ok, err, id)
	}
	if _, ok, _ := st.ConsumePasswordReset(ctx, "hash-one", 150); ok {
		t.Fatal("used token consumed twice")
	}
	if err := st.CreatePasswordReset(ctx,
		&PasswordReset{TokenHash: "expired", UserID: id, CreatedAt: 100, ExpiresAt: 120}); err != nil {
		t.Fatalf("create expired reset: %v", err)
	}
	if _, ok, _ := st.ConsumePasswordReset(ctx, "expired", 120); ok {
		t.Fatal("expired token accepted")
	}
	if err := st.CreatePasswordReset(ctx,
		&PasswordReset{TokenHash: "fresh", UserID: id, CreatedAt: 100, ExpiresAt: 300}); err != nil {
		t.Fatalf("create fresh reset: %v", err)
	}
	if _, err := st.DeleteExpiredPasswordResets(ctx, 250); err != nil {
		t.Fatalf("delete expired: %v", err)
	}
	if _, err := st.GetPasswordReset(ctx, "fresh"); err != nil {
		t.Fatalf("fresh token removed: %v", err)
	}
	if err := st.DeletePasswordResetsForUser(ctx, id); err != nil {
		t.Fatalf("delete for user: %v", err)
	}
	if _, err := st.GetPasswordReset(ctx, "fresh"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete for user left token: %v", err)
	}
}
