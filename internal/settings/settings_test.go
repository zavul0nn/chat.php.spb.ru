package settings

import (
	"context"
	"path/filepath"
	"testing"

	"chat.php.spb/internal/store"
)

func TestDefaultsValid(t *testing.T) {
	s := Defaults()
	s.Normalize()
	if err := Validate(&s); err != nil {
		t.Fatal(err)
	}
}

func TestManagerRoundTrip(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	m, err := NewManager(ctx, st)
	if err != nil {
		t.Fatal(err)
	}
	got := m.Get()
	if got.MsgMaxText != 1000 || got.Title != "CHAT.PHP.SPB.RU" {
		t.Fatalf("unexpected defaults: %+v", got)
	}
	s := m.Clone()
	s.Title = "Changed"
	if err := m.Replace(ctx, s); err != nil {
		t.Fatal(err)
	}
	m2, err := NewManager(ctx, st)
	if err != nil {
		t.Fatal(err)
	}
	if m2.Get().Title != "Changed" {
		t.Fatalf("persisted title = %q", m2.Get().Title)
	}
}
