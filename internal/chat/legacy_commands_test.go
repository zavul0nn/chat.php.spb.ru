package chat

import "testing"

func TestLegacyActionCommands(t *testing.T) {
	text, quit, ok := legacyActionCommand("/bye")
	if !ok || text != "ИСЧЕЗАЕТ" || !quit {
		t.Fatalf("bye command = %q / %v / %v", text, quit, ok)
	}
	text, quit, ok = legacyActionCommand("/krio")
	if !ok || quit || text == "" {
		t.Fatalf("krio command = %q / %v / %v", text, quit, ok)
	}
	if _, _, ok := legacyActionCommand("/ептить"); ok {
		t.Fatal("excluded legacy command was ported")
	}
}
