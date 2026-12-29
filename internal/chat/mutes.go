package chat

import (
	"context"
	"fmt"
	"html"
	"strconv"
	"strings"
	"time"

	"chat.php.spb/internal/settings"
	"chat.php.spb/internal/store"
)

const maxMuteSeconds = 10 * 365 * 24 * 60 * 60

func muteKeyForUserID(id int64) string {
	return "u:" + strconv.FormatInt(id, 10)
}

func muteKeyForGuestNick(nick string) string {
	return "g:" + strings.ToLower(strings.TrimSpace(nick))
}

func muteKeyForPresence(p *Presence) string {
	if p == nil {
		return ""
	}
	if p.Auth && p.UserID != nil {
		return muteKeyForUserID(*p.UserID)
	}
	return muteKeyForGuestNick(p.Nick)
}

// findMuteTargetLocked returns the online presence (if any), the storage key,
// and the canonical nick for a lock/unlock target. Registered users can be
// targeted while offline; guests must be online because their key is their nick.
func (h *Hub) findMuteTargetLocked(nick string) (target *Presence, key, canonical string, ok bool) {
	if target = h.findPresenceByNickLocked(nick); target != nil {
		return target, muteKeyForPresence(target), target.Nick, true
	}
	user, err := h.st.GetUserByNick(context.Background(), nick)
	if err != nil {
		return nil, "", "", false
	}
	return nil, muteKeyForUserID(user.ID), user.Nick, true
}

func (h *Hub) handleMuteCommandLocked(p *Presence, cmd, args string, cfg *settings.Settings) {
	notice := func(msg string) {
		h.noticeLocked(p, html.EscapeString(msg), msg)
	}
	if p.effectiveAccess() < cfg.AccessLevel("mute") {
		notice("Недостаточно прав.")
		return
	}
	fields := strings.Fields(args)
	locking := cmd == "/lock" || cmd == "/mute"
	if locking {
		if len(fields) < 2 {
			notice("Использование: /lock ник время(сек) [причина]")
			return
		}
		seconds, err := strconv.Atoi(fields[1])
		if err != nil || seconds <= 0 {
			notice("Укажите время кляпа в секундах.")
			return
		}
		if int64(seconds) > maxMuteSeconds {
			notice("Слишком большой срок кляпа.")
			return
		}
		reason := strings.TrimSpace(strings.Join(fields[2:], " "))
		if len([]rune(reason)) > 200 {
			notice("Причина слишком длинная (максимум 200 символов).")
			return
		}
		target, key, targetNick, ok := h.findMuteTargetLocked(fields[0])
		if !ok {
			notice("Пользователь не найден.")
			return
		}
		until := time.Now().Add(time.Duration(seconds) * time.Second).Unix()
		mute := &store.UserMute{
			TargetKey: key, Nick: targetNick, MutedUntil: until,
			MutedBy: p.Nick, Reason: reason,
		}
		if target != nil {
			mute.UserID = target.UserID
			target.MuteUntil = until
		} else if user, err := h.st.GetUserByNick(context.Background(), targetNick); err == nil {
			id := user.ID
			mute.UserID = &id
		}
		if err := h.st.SetMute(context.Background(), mute); err != nil {
			h.log.Warn("set mute", "err", err)
			notice("Не удалось выдать кляп.")
			return
		}
		text := fmt.Sprintf("На %s наложен кляп на %d сек, наложил %s", targetNick, seconds, p.Nick)
		if reason != "" {
			text += ". Причина: " + reason
		}
		h.broadcastNoticeLocked("", html.EscapeString(text), text, 0)
		return
	}
	if len(fields) < 1 {
		notice("Использование: /unlock ник")
		return
	}
	target, key, targetNick, ok := h.findMuteTargetLocked(fields[0])
	if !ok {
		notice("Пользователь не найден.")
		return
	}
	until, err := h.st.GetMuteUntil(context.Background(), key)
	if err != nil {
		h.log.Warn("get mute", "err", err)
		notice("Не удалось снять кляп.")
		return
	}
	if until <= time.Now().Unix() {
		notice("На пользователе нет активного кляпа.")
		return
	}
	if err := h.st.DeleteMute(context.Background(), key); err != nil {
		h.log.Warn("delete mute", "err", err)
		notice("Не удалось снять кляп.")
		return
	}
	if target != nil {
		target.MuteUntil = 0
	}
	text := fmt.Sprintf("Кляп с %s снят, снял %s", targetNick, p.Nick)
	h.broadcastNoticeLocked("", html.EscapeString(text), text, 0)
}
