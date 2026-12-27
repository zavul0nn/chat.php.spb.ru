package settings

import (
	"context"
	"encoding/json"
	"fmt"
	"sync/atomic"

	"chat.php.spb/internal/store"
)

const dbKey = "settings.chat"

// Manager holds the current settings in memory and persists them as one JSON
// document in the settings table.
type Manager struct {
	st  *store.Store
	cur atomic.Pointer[Settings]
}

func NewManager(ctx context.Context, st *store.Store) (*Manager, error) {
	m := &Manager{st: st}
	s := Defaults()
	raw, ok, err := st.GetSetting(ctx, dbKey)
	if err != nil {
		return nil, err
	}
	if ok && raw != "" {
		if err := json.Unmarshal([]byte(raw), &s); err != nil {
			return nil, fmt.Errorf("decode chat settings: %w", err)
		}
	}
	s.Normalize()
	if !ok {
		if err := m.save(ctx, &s); err != nil {
			return nil, err
		}
	}
	m.cur.Store(&s)
	return m, nil
}

// Get returns the current immutable snapshot. Callers must not mutate it.
func (m *Manager) Get() *Settings { return m.cur.Load() }

// Clone returns a deep copy that may be modified and passed to Replace.
func (m *Manager) Clone() Settings {
	src := m.Get()
	b, _ := json.Marshal(src)
	var out Settings
	_ = json.Unmarshal(b, &out)
	return out
}

func (m *Manager) Replace(ctx context.Context, s Settings) error {
	s.Normalize()
	if err := Validate(&s); err != nil {
		return err
	}
	if err := m.save(ctx, &s); err != nil {
		return err
	}
	m.cur.Store(&s)
	return nil
}

func (m *Manager) save(ctx context.Context, s *Settings) error {
	b, err := json.Marshal(s)
	if err != nil {
		return fmt.Errorf("encode chat settings: %w", err)
	}
	return m.st.SetSetting(ctx, dbKey, string(b))
}

// Validate checks invariants that should prevent an admin from bricking the
// chat. Most ranges are simply clamped in Normalize.
func Validate(s *Settings) error {
	if s.MsgMaxText < 20 || s.MsgMaxText > 100000 {
		return fmt.Errorf("msg_max_text must be between 20 and 100000")
	}
	if s.MsgMaxHTML < s.MsgMaxText {
		return fmt.Errorf("msg_max_html must be at least msg_max_text")
	}
	if s.OnlineLimit < -1 {
		return fmt.Errorf("online_limit must be -1, 0 or positive")
	}
	if s.NewRegistrationMode < 0 || s.NewRegistrationMode > 5 {
		return fmt.Errorf("new_registration_mode must be 0..5")
	}
	for name, v := range map[string]int{
		"join_mode": s.JoinMode, "talk_mode": s.TalkMode,
		"talk_priv_mode": s.TalkPrivMode, "view_mode": s.ViewMode,
	} {
		if v < 0 || v > 4 {
			return fmt.Errorf("%s must be 0..4", name)
		}
	}
	if s.PasswordMinLength > 128 {
		return fmt.Errorf("password_min_length is too large")
	}
	for _, p := range []string{s.DefaultTheme} {
		if p == "" {
			return fmt.Errorf("default_theme must not be empty")
		}
	}
	return nil
}
