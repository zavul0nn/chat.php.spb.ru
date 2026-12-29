package chat

import "testing"

func TestMuteKeys(t *testing.T) {
	id := int64(42)
	authed := &Presence{Nick: "Alice", Auth: true, UserID: &id}
	if got := muteKeyForPresence(authed); got != "u:42" {
		t.Fatalf("auth mute key = %q", got)
	}
	guest := &Presence{Nick: "Гость123"}
	if got := muteKeyForPresence(guest); got != "g:гость123" {
		t.Fatalf("guest mute key = %q", got)
	}
}
