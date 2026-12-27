package server

import (
	"net/http/httptest"
	"strings"
	"testing"

	"chat.php.spb/internal/domain"
	"chat.php.spb/internal/settings"
)

func TestBuildProfileEventRows(t *testing.T) {
	cfg := settings.Defaults()
	if cfg.Events.Notice.Save || !cfg.Events.MentionFirst.Save ||
		!cfg.Events.MentionFirst.Notify || !cfg.Events.MentionFirst.Sound {
		t.Fatalf("unexpected default event settings: %+v", cfg.Events)
	}
	notify := false
	sound := true
	save := true
	cooldown := 7
	us := domain.UserSettings{Events: map[string]domain.EventOverride{
		"mention_first": {Notify: &notify, Sound: &sound, Save: &save, CooldownSeconds: &cooldown},
	}}
	rows := buildProfileEventRows(us, &cfg)
	if len(rows) != len(profileEventDefs) {
		t.Fatalf("rows = %d, want %d", len(rows), len(profileEventDefs))
	}
	byKey := map[string]profileEventRow{}
	for _, row := range rows {
		byKey[row.Key] = row
	}
	m1 := byKey["mention_first"]
	if m1.Notify != "0" || m1.Sound != "1" || m1.Save != "1" || m1.Cooldown != "7" {
		t.Fatalf("unexpected mention_first row: %+v", m1)
	}
	if m1.DefaultNotify != true || m1.DefaultSound != true || m1.DefaultCooldown != 60 {
		t.Fatalf("unexpected mention_first defaults: %+v", m1)
	}
	notice := byKey["notice"]
	if notice.Notify != "" || notice.Sound != "" || notice.Save != "" || notice.Cooldown != "" {
		t.Fatalf("notice row should inherit by default: %+v", notice)
	}
	if notice.DefaultNotify || notice.DefaultSound || notice.DefaultSave || notice.DefaultCooldown != 60 {
		t.Fatalf("unexpected notice defaults: %+v", notice)
	}
}

func TestParseEventOverride(t *testing.T) {
	req := httptest.NewRequest("POST", "/profile/events",
		strings.NewReader("event_mention_first_notify=0&event_mention_first_sound=1&event_mention_first_save=1&event_mention_first_cooldown=7"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	ov, err := parseEventOverride(req, "mention_first")
	if err != nil {
		t.Fatalf("parseEventOverride: %v", err)
	}
	if ov.Notify == nil || *ov.Notify || ov.Sound == nil || !*ov.Sound ||
		ov.Save == nil || !*ov.Save || ov.CooldownSeconds == nil || *ov.CooldownSeconds != 7 {
		t.Fatalf("unexpected override: %+v", ov)
	}
	empty := httptest.NewRequest("POST", "/profile/events", strings.NewReader(""))
	empty.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	ov, err = parseEventOverride(empty, "join")
	if err != nil || ov.Notify != nil || ov.Sound != nil || ov.Save != nil || ov.CooldownSeconds != nil {
		t.Fatalf("empty override = (%+v, %v), want all nil", ov, err)
	}
	bad := httptest.NewRequest("POST", "/profile/events",
		strings.NewReader("event_join_cooldown=-1"))
	bad.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if _, err := parseEventOverride(bad, "join"); err == nil {
		t.Fatal("negative cooldown accepted")
	}
}
