package domain

import "chat.php.spb/internal/settings"

// CanUseByMode implements the old join/talk/view mode checks. Admins (access
// above zero) bypass the good-moderation restrictions, as in the legacy chat.
func CanUseByMode(mode int, auth bool, good, access int) bool {
	if access > 0 {
		return true
	}
	switch mode {
	case settings.ModeEveryone:
		return true
	case settings.ModeAuthed:
		return auth
	case settings.ModeGood:
		return auth && (good == 0 || good == 1)
	case settings.ModeApproved:
		return auth && good == 1
	case settings.ModeAdmins:
		return false
	default:
		return false
	}
}

func CanRegister(mode int, auth bool, access int) bool {
	switch mode {
	case settings.RegModeEveryone:
		return true
	case settings.RegModeDisabled:
		return false
	case settings.RegModeAuthed:
		return auth
	case settings.RegModeAdmins100:
		return auth && access >= 100
	case settings.RegModeAdmins900:
		return auth && access >= 900
	case settings.RegModeAdmins1000:
		return auth && access >= 1000
	default:
		return false
	}
}

// GoodBlocked reports the legacy "good==3" state (blocked by moderation).
func GoodBlocked(good int) bool { return good == 3 }
