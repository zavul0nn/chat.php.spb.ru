package domain

import (
	"encoding/json"
	"net/mail"
	"strings"
)

// Profile holds the registration questionnaire. It is stored as JSON in the
// users.profile_json column.
type Profile struct {
	Name                  string `json:"name,omitempty"`
	BirthYear             int    `json:"birth_year,omitempty"`
	PublicEmail           string `json:"public_email,omitempty"`
	AllowPasswordRecovery bool   `json:"allow_password_recovery"`
	Location              string `json:"location,omitempty"`
	Sex                   int    `json:"sex,omitempty"` // 0 unknown/hidden, 1 male, 2 female
	ICQ                   string `json:"icq,omitempty"`
	URL                   string `json:"url,omitempty"`
	Eye                   string `json:"eye,omitempty"`
	Hair                  string `json:"hair,omitempty"`
	Height                string `json:"height,omitempty"`
	About                 string `json:"about,omitempty"`
}

func DefaultProfile() Profile {
	return Profile{AllowPasswordRecovery: true}
}

func LoadProfile(raw string) Profile {
	p := DefaultProfile()
	if raw != "" {
		_ = json.Unmarshal([]byte(raw), &p)
	}
	return p
}

func (p Profile) JSON() string {
	b, _ := json.Marshal(p)
	return string(b)
}

// ValidEmail is a pragmatic check: parseable address with a dotted domain.
func ValidEmail(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 254 {
		return false
	}
	addr, err := mail.ParseAddress(s)
	if err != nil || addr.Address != s {
		return false
	}
	at := strings.LastIndex(s, "@")
	if at <= 0 {
		return false
	}
	domain := s[at+1:]
	dot := strings.LastIndex(domain, ".")
	return dot > 0 && dot < len(domain)-1
}
