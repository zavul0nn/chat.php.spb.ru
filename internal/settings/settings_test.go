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

func TestMediaDefaultsAreModern(t *testing.T) {
	s := Defaults()
	if s.PhotoMaxFileMB != 25 || s.PhotoAlbumQuotaMB != 500 ||
		s.PhotoMaxWidth != 8000 || s.PhotoMaxHeight != 8000 ||
		s.PhotoPerPage != 30 || s.GraphicNickMaxFileKB != 50 {
		t.Fatalf("unexpected media defaults: %+v", s)
	}
	if s.PhotoMaxFileBytes() != 25<<20 || s.PhotoAlbumQuotaBytes() != 500<<20 ||
		s.GraphicNickMaxFileBytes() != 50<<10 {
		t.Fatalf("unexpected media byte sizes")
	}
	if len(s.ServiceLinks) != 3 || len(s.ServiceCommands) != 3 {
		t.Fatalf("unexpected service defaults: %#v / %#v", s.ServiceLinks, s.ServiceCommands)
	}
	if s.RulesHTML == "" {
		t.Fatal("default rules are empty")
	}
	if s.Rights["mute"] != 600 || s.Rights["mute_skip"] != 100 {
		t.Fatalf("unexpected mute rights: %#v", s.Rights)
	}
	if s.Rights["invisible"] != 1000 || s.Rights["viewprivate"] != 1000 {
		t.Fatalf("unexpected privacy rights: %#v", s.Rights)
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
