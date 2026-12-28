package chat

import (
	"encoding/json"
	"testing"

	"chat.php.spb/internal/settings"
	"chat.php.spb/internal/store"
)

func TestGraphicNickURL(t *testing.T) {
	if got := GraphicNickURL(42, 1700000000); got != "/media/nick/42?v=1700000000" {
		t.Fatalf("GraphicNickURL = %q", got)
	}
	if got := GraphicNickURL(42, 0); got != "/media/nick/42" {
		t.Fatalf("GraphicNickURL without version = %q", got)
	}
}

func TestGraphicNickInMessageAndPresence(t *testing.T) {
	meta, err := json.Marshal(messageMeta{
		GraphicNick: "/media/nick/7?v=123",
		Auth:        true,
	})
	if err != nil {
		t.Fatal(err)
	}
	view := messageViewFromStored(store.Message{
		Kind: "public", FromNick: "Alice", Text: "hello", MetaJSON: string(meta),
	}, false)
	if view.From == nil || view.From.GraphicNick != "/media/nick/7?v=123" {
		t.Fatalf("message from = %#v", view.From)
	}
	p := &Presence{Nick: "Alice", Auth: true, GraphicNick: "/media/nick/7?v=123"}
	if got := p.brief().GraphicNick; got != "/media/nick/7?v=123" {
		t.Fatalf("brief graphic nick = %q", got)
	}
	cfg := settings.Defaults()
	info := p.userInfo(&cfg, false)
	if info.GraphicNick != "/media/nick/7?v=123" {
		t.Fatalf("user info graphic nick = %q", info.GraphicNick)
	}
}
