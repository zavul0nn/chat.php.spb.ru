package moderation

import (
	"context"
	"strconv"

	"chat.php.spb/internal/domain"
	"chat.php.spb/internal/store"
)

type BanCandidate struct {
	Nick          string
	IP            string
	Host          string
	Access        int
	Authenticated bool
}

// MatchesBan checks the legacy 5-field mask semantics for the fields that
// remain relevant: nick, access level and host/IP. The old usernum and browser
// fields are intentionally not present.
func MatchesBan(b *store.Ban, c BanCandidate) bool {
	if b.Nick != "" && b.Nick != "*" && !domain.MatchWildcard(b.Nick, c.Nick) {
		return false
	}
	access := -1
	if c.Authenticated {
		access = c.Access
	}
	if b.Access != "" && b.Access != "*" &&
		!domain.MatchWildcard(b.Access, strconv.Itoa(access)) {
		return false
	}
	if b.Host != "" && b.Host != "*" {
		if !domain.MatchWildcard(b.Host, c.IP) && (c.Host == "" || !domain.MatchWildcard(b.Host, c.Host)) {
			return false
		}
	}
	return true
}

// FindBan returns the active ban matching the candidate, if any.
func FindBan(ctx context.Context, st *store.Store, c BanCandidate, now int64) (*store.Ban, error) {
	bans, err := st.ListActiveBans(ctx, now)
	if err != nil {
		return nil, err
	}
	for i := range bans {
		if MatchesBan(&bans[i], c) {
			return &bans[i], nil
		}
	}
	return nil, nil
}
