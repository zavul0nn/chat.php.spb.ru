package chat

import (
	"testing"

	"chat.php.spb/internal/settings"
)

func TestInvisibleIsHiddenFromOnlineLists(t *testing.T) {
	cfg := settings.Defaults()
	h := &Hub{presences: map[string]*Presence{
		"hidden":  {Nick: "Hidden", Invisible: true, Room: "main"},
		"visible": {Nick: "Visible", Room: "main"},
	}}
	list := h.userListLocked("main", 0, &cfg, false)
	if len(list) != 1 || list[0].Nick != "Visible" {
		t.Fatalf("online list = %#v", list)
	}
	nicks := h.OnlineNicks()
	if len(nicks) != 1 || nicks[0] != "Visible" {
		t.Fatalf("online nicks = %#v", nicks)
	}
}

func TestPrivateViewerRuntimeState(t *testing.T) {
	id := int64(7)
	h := &Hub{presences: map[string]*Presence{
		"owner": {Nick: "Owner", Auth: true, UserID: &id, client: &client{}},
	}}
	if n := h.SetPrivateViewer(id, true); n != 1 {
		t.Fatalf("set viewer presences = %d", n)
	}
	online, viewing := h.PrivateViewerState(id)
	if online != 1 || !viewing {
		t.Fatalf("state = %d/%v", online, viewing)
	}
	if n := h.SetPrivateViewer(id, false); n != 1 {
		t.Fatalf("clear viewer presences = %d", n)
	}
	if online, viewing = h.PrivateViewerState(id); online != 1 || viewing {
		t.Fatalf("cleared state = %d/%v", online, viewing)
	}
}
