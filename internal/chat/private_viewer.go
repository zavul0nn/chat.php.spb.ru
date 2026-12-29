package chat

import (
	"context"
	"html"

	"chat.php.spb/internal/settings"
)

// handlePrivateViewerCommandLocked toggles the current admin's live copy of
// private messages. It intentionally does not persist: closing/reconnecting
// the chat switches the viewer off again.
func (h *Hub) handlePrivateViewerCommandLocked(p *Presence, cmd string, cfg *settings.Settings) {
	notice := func(msg string) {
		h.noticeLocked(p, html.EscapeString(msg), msg)
	}
	if p.effectiveAccess() < cfg.AccessLevel("viewprivate") {
		notice("Недостаточно прав.")
		return
	}
	on := cmd == "/vprivon"
	if p.ViewPrivate == on {
		if on {
			notice("Просмотр личных сообщений уже включён.")
		} else {
			notice("Просмотр личных сообщений уже выключен.")
		}
		return
	}
	if p.Auth && p.UserID != nil {
		for _, q := range h.presences {
			if q.Auth && q.UserID != nil && *q.UserID == *p.UserID {
				q.ViewPrivate = on
			}
		}
	} else {
		p.ViewPrivate = on
	}
	action := "vprivon"
	state := "включил"
	if !on {
		action = "vprivoff"
		state = "выключил"
	}
	h.logAdmin(context.Background(), p.UserID, p.Nick, action, "",
		"просмотр личных сообщений: "+state, p.IP)
	text := "Пользователь " + p.Nick + " " + state + " чтение приватов"
	h.notifyAdminsLocked(cfg.AccessLevel("viewprivate"), html.EscapeString(text), text)
}

func (h *Hub) notifyPrivateViewersLocked(sender, target *Presence, messageHTML, messageText string, cfg *settings.Settings) {
	minAccess := cfg.AccessLevel("viewprivate")
	if sender == nil || target == nil {
		return
	}
	for _, viewer := range h.presences {
		if viewer == sender || viewer == target || !viewer.ViewPrivate ||
			viewer.client == nil || viewer.effectiveAccess() < minAccess {
			continue
		}
		htmlText := "<b>Приват:</b> <i>" + html.EscapeString(sender.Nick) +
			"</i> → <i>" + html.EscapeString(target.Nick) + "</i>: " +
			`<span class="private-viewer-message">` + messageHTML + "</span>"
		text := "Приват: " + sender.Nick + " → " + target.Nick + ": " + messageText
		h.noticeLocked(viewer, htmlText, text)
	}
}
