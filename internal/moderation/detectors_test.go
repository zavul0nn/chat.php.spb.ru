package moderation

import (
	"testing"
	"time"

	"chat.php.spb/internal/settings"
)

func TestCaps(t *testing.T) {
	cfg := settings.Defaults()
	var st DetectorState
	d := st.CheckCaps("THIS IS A VERY LOUD MESSAGE INDEED", 0, &cfg)
	if d == nil || d.Kind != "caps" || d.BanSeconds == 0 {
		t.Fatalf("expected caps ban, got %+v", d)
	}
	if d := st.CheckCaps("normal text", 0, &cfg); d != nil {
		t.Fatalf("normal text unexpectedly triggered: %+v", d)
	}
}

func TestChars(t *testing.T) {
	cfg := settings.Defaults()
	var st DetectorState
	if d := st.CheckChars("нормально", 0, &cfg); d != nil {
		t.Fatalf("unexpected: %+v", d)
	}
	d := st.CheckChars("ааааааааааа", 0, &cfg)
	if d == nil || d.Kind != "chars" || d.BanSeconds == 0 {
		t.Fatalf("expected chars ban: %+v", d)
	}
}

func TestRep(t *testing.T) {
	cfg := settings.Defaults()
	var st DetectorState
	now := time.Now()
	for i := 0; i < 3; i++ {
		st.AddHistory(MsgRecord{At: now, Text: "привет", Size: 6})
	}
	d := st.CheckRep(0, &cfg)
	if d == nil || d.Kind != "rep" || d.BanSeconds == 0 {
		t.Fatalf("expected rep ban: %+v", d)
	}
}

func TestFloodMessages(t *testing.T) {
	cfg := settings.Defaults()
	var st DetectorState
	now := time.Now()
	for i := 0; i < 6; i++ {
		st.AddHistory(MsgRecord{At: now, Text: "x", Size: 1})
	}
	d := st.CheckFlood(0, &cfg)
	if d == nil || d.Kind != "flood" || d.BanSeconds == 0 {
		t.Fatalf("expected flood ban: %+v", d)
	}
}
