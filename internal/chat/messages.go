package chat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"chat.php.spb/internal/domain"
	"chat.php.spb/internal/moderation"
	"chat.php.spb/internal/settings"
	"chat.php.spb/internal/store"
)

func (h *Hub) handleIncoming(p *Presence, c *client, data []byte) {
	var in incoming
	if err := json.Unmarshal(data, &in); err != nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.presences[p.Key] != p || p.client != c {
		return
	}
	switch in.Type {
	case "ping":
		c.enqueueJSON(map[string]any{"type": "pong", "t": in.T})
	case "send":
		h.handleSendLocked(p, c, in.Text, in.To)
	case "ignore":
		h.handleIgnoreLocked(p, in.Nick, in.Action)
	case "room":
		h.switchRoomLocked(p, in.Room)
	case "status":
		if in.Index != nil {
			h.setStatusLocked(p, *in.Index)
		}
	case "my_status":
		h.setMyStatusLocked(p, in.Text)
	case "pingall_result":
		h.recordPingAllResultLocked(p, in.ID)
	}
}

func (h *Hub) handleSendLocked(p *Presence, c *client, raw, to string) {
	if strings.TrimSpace(raw) == "" {
		return
	}
	cfg := h.cfg.Get()
	if p.MuteUntil > time.Now().Unix() && p.effectiveAccess() < cfg.AccessLevel("mute_skip") {
		remaining := p.MuteUntil - time.Now().Unix()
		msg := fmt.Sprintf("Вы не можете посылать сообщение, т.к. на Вас наложен кляп. Через %d сек он будет снят.", remaining)
		h.noticeLocked(p, html.EscapeString(msg), msg)
		return
	}
	if cmd, args, ok := parseCommand(raw); ok {
		if cmd == "/lock" || cmd == "/unlock" || cmd == "/mute" || cmd == "/unmute" {
			h.handleMuteCommandLocked(p, cmd, args, cfg)
			return
		}
		if h.handleCommandLocked(p, c, cmd, args, to) {
			return
		}
	}
	h.sendTextLocked(p, c, raw, "public", to, true)
}

func parseCommand(text string) (cmd, args string, ok bool) {
	t := strings.TrimLeft(text, " \t")
	if len(t) < 2 || (t[0] != '/' && t[0] != '.') {
		return "", "", false
	}
	i := strings.IndexAny(t, " \t")
	if i < 0 {
		i = len(t)
	}
	token := t[:i]
	runes := []rune(token)
	if len(runes) < 2 || len(runes) > 17 {
		return "", "", false
	}
	for _, r := range runes[1:] {
		if !unicode.IsLetter(r) && !(r >= '0' && r <= '9') {
			return "", "", false
		}
	}
	return strings.ToLower(token), strings.TrimSpace(t[i:]), true
}

func (h *Hub) handleCommandLocked(p *Presence, c *client, cmd, args, to string) bool {
	cfg := h.cfg.Get()
	access := p.effectiveAccess()
	notice := func(msg string) {
		h.noticeLocked(p, html.EscapeString(msg), msg)
	}
	if text, quit, ok := legacyActionCommand(cmd); ok {
		h.sendTextLocked(p, c, text, "action", to, true)
		if quit {
			h.quitPresenceLocked(p, cfg)
		}
		return true
	}
	switch cmd {
	case "/me", ".ме", ".ми":
		if strings.TrimSpace(args) == "" {
			notice("Пустое сообщение. Попробуйте: /me текст")
			return true
		}
		h.sendTextLocked(p, c, args, "action", to, true)
		return true
	case "/big":
		if access < cfg.AccessLevel("alertmsg") {
			notice("Недостаточно прав.")
			return true
		}
		if strings.TrimSpace(args) == "" {
			notice("Пустое сообщение. Попробуйте: /big текст")
			return true
		}
		h.sendTextLocked(p, c, args, "big", to, true)
		return true
	case "/away":
		h.handleAwayLocked(p, c, args, cfg)
		return true
	case "/who", "/w":
		h.handleWhoLocked(p, cfg)
		return true
	case "/p", "/ping":
		c.enqueueJSON(map[string]any{"type": "ping_request"})
		return true
	case "/pa", "/pingall":
		h.handlePingAllLocked(p, cfg)
		return true
	case "/topic", "/t":
		h.handleTopicLocked(p, args, false, cfg)
		return true
	case "/htmltopic":
		h.handleTopicLocked(p, args, true, cfg)
		return true
	case "/quit", "/exit", "/part":
		h.quitPresenceLocked(p, cfg)
		return true
	case "/help", "/помощь":
		h.handleHelpLocked(p)
		return true
	case "/vprivon", "/vprivoff":
		h.handlePrivateViewerCommandLocked(p, cmd, cfg)
		return true
	case "/op", "/sop":
		h.handleOpLocked(p, cmd, args, cfg)
		return true
	case "/deop":
		h.handleDeopLocked(p, args, cfg)
		return true
	case "/clear":
		if access < cfg.AccessLevel("/clear") {
			notice("Недостаточно прав.")
			return true
		}
		if n, err := h.st.ClearMessages(context.Background(), ""); err != nil {
			h.log.Warn("clear messages", "err", err)
			notice("Не удалось очистить буфер.")
			return true
		} else {
			_ = n
		}
		payload, _ := json.Marshal(map[string]any{"type": "history_cleared"})
		for _, q := range h.presences {
			if q.client != nil {
				q.client.enqueue(payload)
			}
		}
		h.broadcastNoticeLocked("", "Буфер сообщений очищен (администратор "+html.EscapeString(p.Nick)+").",
			"Буфер сообщений очищен (администратор "+p.Nick+").", 0)
		h.logAdmin(context.Background(), p.UserID, p.Nick, "clear_history", "", "", p.IP)
		return true
	case "/ignore":
		h.handleTotalIgnoreLocked(p, args, true, cfg)
		return true
	case "/unignore":
		h.handleTotalIgnoreLocked(p, args, false, cfg)
		return true
	case "/join", "/room":
		if strings.TrimSpace(args) == "" {
			h.handleRoomsLocked(p, cfg)
		} else {
			h.switchRoomLocked(p, strings.Fields(args)[0])
		}
		return true
	case "/rooms":
		h.handleRoomsLocked(p, cfg)
		return true
	case "/msg", "/pm":
		fields := strings.Fields(args)
		if len(fields) < 2 {
			notice("Использование: /msg ник текст")
			return true
		}
		target := fields[0]
		text := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(args), fields[0]))
		h.sendTextLocked(p, c, text, "private", target, true)
		return true
	case "/textflood", "/joinflood", "/scrollflood":
		notice("Эта команда удалена в новой версии.")
		return true
	}
	return false
}

func (h *Hub) quitPresenceLocked(p *Presence, cfg *settings.Settings) {
	if !p.Auth {
		if err := h.st.ClearGuestSessionNick(context.Background(), p.SessionID); err != nil {
			h.log.Warn("clear guest nick", "err", err)
		}
	}
	h.removePresenceLocked(p, cfg, "", "Вы покинули чат.", "/", false, true)
}

func resolveTranslit(us domain.UserSettings, cfg *settings.Settings) bool {
	if cfg.TranslitUserAllowed {
		switch us.TransliterateMode {
		case 1:
			return true
		case 2:
			return false
		default:
			return cfg.TranslitDefault
		}
	}
	return cfg.TranslitDefault
}

func isTotalIgnored(cfg *settings.Settings, nick string) bool {
	for _, n := range cfg.TotalIgnore {
		if strings.EqualFold(n, nick) {
			return true
		}
	}
	return false
}

func (h *Hub) handleAwayLocked(p *Presence, c *client, args string, cfg *settings.Settings) {
	notice := func(msg string) { h.noticeLocked(p, html.EscapeString(msg), msg) }
	if cfg.AwaySize < 1 {
		notice("В данном чате эта команда отключена администратором.")
		return
	}
	text := strings.TrimSpace(args)
	if text == "" {
		text = "я временно отсутствую..."
	}
	text, _ = moderation.CleanMessage(text, cfg.AwaySize)
	if text == "" {
		text = "я временно отсутствую..."
	}
	// The old chat published an action message "away: ..." and then marked the
	// user as away in the user list.
	h.sendTextLocked(p, c, "away: "+text, "action", "", false)
	if h.presences[p.Key] != p {
		return
	}
	p.Away = text
	h.broadcastUsersLocked(p.Room, cfg)
	h.sendSelfUpdateLocked(p, cfg)
}

func (h *Hub) handleWhoLocked(p *Presence, cfg *settings.Settings) {
	if p.effectiveAccess() < cfg.AccessLevel("/who") {
		h.noticeLocked(p, "Недостаточно прав.", "Недостаточно прав.")
		return
	}
	access := p.effectiveAccess()
	showIP := access >= cfg.AccessLevel("ip")
	users := h.userListLocked("", access, cfg, true)
	var tb strings.Builder
	tb.WriteString("Кто в чате:\n")
	var hb strings.Builder
	hb.WriteString(`<table class="who-table"><tr><th>Ник</th><th>Уровень</th>`)
	if showIP {
		hb.WriteString("<th>IP</th><th>Хост</th>")
	}
	hb.WriteString("<th>Комната</th></tr>")
	for _, u := range users {
		lost := ""
		if u.Lost {
			lost = " [нет связи]"
		}
		fmt.Fprintf(&tb, "%s (%d) [%s]%s\n", u.Nick, u.Access, u.Room, lost)
		hb.WriteString("<tr><td>" + html.EscapeString(u.Nick) + "</td><td>" +
			fmt.Sprintf("%d", u.Access) + "</td>")
		if showIP {
			hb.WriteString("<td>" + html.EscapeString(u.IP) + "</td><td>" +
				html.EscapeString(u.Host) + "</td>")
		}
		hb.WriteString("<td>" + html.EscapeString(u.Room) + "</td></tr>")
	}
	hb.WriteString("</table>")
	h.noticeLocked(p, hb.String(), tb.String())
}

func (h *Hub) handlePingAllLocked(p *Presence, cfg *settings.Settings) {
	if p.effectiveAccess() < cfg.AccessLevel("/pingall") {
		h.noticeLocked(p, "Недостаточно прав.", "Недостаточно прав.")
		return
	}
	id := fmt.Sprintf("%d", time.Now().UnixNano())
	h.pingRounds[id] = &pingRound{
		requester: p, started: time.Now(), results: map[string]int64{},
	}
	payload, _ := json.Marshal(map[string]any{"type": "pingall", "id": id})
	for _, q := range h.presences {
		if q.client != nil {
			q.client.enqueue(payload)
		}
	}
	text := "/pingall by " + p.Nick
	h.notifyAdminsLocked(cfg.AccessLevel("viewpingall"), html.EscapeString(text), text)
	h.logAdmin(context.Background(), p.UserID, p.Nick, "pingall", "", "", p.IP)
	go func(id string) {
		time.Sleep(3 * time.Second)
		h.finishPingAll(id)
	}(id)
}

func (h *Hub) recordPingAllResultLocked(p *Presence, id string) {
	round := h.pingRounds[id]
	if round == nil {
		return
	}
	if _, ok := round.results[p.Nick]; !ok {
		round.results[p.Nick] = time.Since(round.started).Milliseconds()
	}
}

func (h *Hub) finishPingAll(id string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	round := h.pingRounds[id]
	if round == nil {
		return
	}
	delete(h.pingRounds, id)
	cfg := h.cfg.Get()
	var lines []string
	nicks := make([]string, 0, len(h.presences))
	for _, q := range h.presences {
		if q.client != nil {
			nicks = append(nicks, q.Nick)
		}
	}
	sortStringsFold(nicks)
	for _, nick := range nicks {
		if ms, ok := round.results[nick]; ok {
			lines = append(lines, fmt.Sprintf("%s: %d ms", nick, ms))
		} else {
			lines = append(lines, fmt.Sprintf("%s: нет ответа", nick))
		}
	}
	text := "PINGALL:\n" + strings.Join(lines, "\n")
	htmlText := strings.ReplaceAll(html.EscapeString(text), "\n", "<br>")
	h.notifyAdminsLocked(cfg.AccessLevel("viewpingall"), htmlText, text)
}

func sortStringsFold(list []string) {
	// insertion sort keeps this file dependency-free and the list is tiny
	for i := 1; i < len(list); i++ {
		for j := i; j > 0 && strings.ToLower(list[j]) < strings.ToLower(list[j-1]); j-- {
			list[j], list[j-1] = list[j-1], list[j]
		}
	}
}

func (h *Hub) handleTopicLocked(p *Presence, args string, extended bool, cfg *settings.Settings) {
	access := p.effectiveAccess()
	right := "/topic"
	if extended {
		right = "/htmltopic"
	}
	if access < cfg.AccessLevel(right) {
		h.noticeLocked(p, "Недостаточно прав.", "Недостаточно прав.")
		return
	}
	htmlTopic, plain := moderation.SanitizeTopic(args, extended)
	if strings.TrimSpace(args) != "" && htmlTopic == "" {
		h.noticeLocked(p, "Некорректный HTML топика.", "Некорректный HTML топика.")
		return
	}
	if err := h.st.UpdateRoomTopic(context.Background(), p.Room, htmlTopic, plain, p.Nick, time.Now().Unix()); err != nil {
		h.log.Warn("update topic", "err", err)
		h.noticeLocked(p, "Не удалось сохранить топик.", "Не удалось сохранить топик.")
		return
	}
	h.broadcastTopicLocked(p.Room, cfg)
	h.logAdmin(context.Background(), p.UserID, p.Nick, "topic", p.Room, plain, p.IP)
}

func (h *Hub) handleHelpLocked(p *Presence) {
	text := `Команды чата:
/me текст — действие от третьего лица
/away [текст] — статус "отошёл"
/who — кто в чате (админам)
/ping — измерить задержку
/pingall — пинг всех (админам)
/topic текст — сменить топик (админам)
/big текст — большое сообщение (админам)
/op ник — выдать временные права 300
/sop ник — выдать временные права 900
/deop ник — снять временные права
/ignore ник — тотальный игнор (админам)
/unignore ник|* — снять тотальный игнор (админам)
/clear — очистить буфер (админам)
/join комната — перейти в комнату
/rooms — список комнат
/msg ник текст — личное сообщение
/quit — выйти из чата`
	htmlText := strings.ReplaceAll(html.EscapeString(text), "\n", "<br>")
	h.noticeLocked(p, htmlText, text)
}

func (h *Hub) handleOpLocked(p *Presence, cmd, args string, cfg *settings.Settings) {
	notice := func(msg string) { h.noticeLocked(p, html.EscapeString(msg), msg) }
	access := p.effectiveAccess()
	if access < cfg.AccessLevel(cmd) {
		notice("Недостаточно прав.")
		return
	}
	acc := 300
	flag := "o"
	if cmd == "/sop" {
		acc = 900
		flag = "O"
	}
	nicks := strings.Fields(args)
	if len(nicks) == 0 {
		notice("Использование: " + cmd + " ник [ник...]")
		return
	}
	var changed []string
	rooms := map[string]bool{p.Room: true}
	for _, n := range nicks {
		target := h.findPresenceByNickLocked(n)
		if target == nil {
			continue
		}
		if target.effectiveAccess() < acc {
			target.TempAccess = acc
			changed = append(changed, target.Nick)
			rooms[target.Room] = true
			h.sendSelfUpdateLocked(target, cfg)
			if !target.Auth {
				notice("Warning: user " + target.Nick + " not identified!")
			}
		}
	}
	if len(changed) == 0 {
		return
	}
	text := "*** " + p.Nick + " sets mode: +" + flag + " " + strings.Join(changed, " ")
	h.broadcastNoticeLocked(p.Room, html.EscapeString(text), text, 0)
	for room := range rooms {
		h.broadcastUsersLocked(room, cfg)
	}
	h.logAdmin(context.Background(), p.UserID, p.Nick, "mode", strings.Join(changed, ","), text, p.IP)
}

func (h *Hub) handleDeopLocked(p *Presence, args string, cfg *settings.Settings) {
	notice := func(msg string) { h.noticeLocked(p, html.EscapeString(msg), msg) }
	access := p.effectiveAccess()
	if access < cfg.AccessLevel("/deop") {
		notice("Недостаточно прав.")
		return
	}
	nicks := strings.Fields(args)
	if len(nicks) == 0 {
		notice("Использование: /deop ник [ник...]")
		return
	}
	var changed []string
	rooms := map[string]bool{p.Room: true}
	for _, n := range nicks {
		target := h.findPresenceByNickLocked(n)
		if target == nil {
			continue
		}
		if target != p && target.effectiveAccess() >= access {
			continue
		}
		if target.TempAccess != 0 {
			target.TempAccess = 0
			changed = append(changed, target.Nick)
			rooms[target.Room] = true
			h.sendSelfUpdateLocked(target, cfg)
		}
	}
	if len(changed) == 0 {
		return
	}
	text := "*** " + p.Nick + " sets mode: -o " + strings.Join(changed, " ")
	h.broadcastNoticeLocked(p.Room, html.EscapeString(text), text, 0)
	for room := range rooms {
		h.broadcastUsersLocked(room, cfg)
	}
	h.logAdmin(context.Background(), p.UserID, p.Nick, "mode", strings.Join(changed, ","), text, p.IP)
}

func (h *Hub) handleTotalIgnoreLocked(p *Presence, args string, add bool, cfg *settings.Settings) {
	notice := func(msg string) { h.noticeLocked(p, html.EscapeString(msg), msg) }
	right := "/ignore"
	if !add {
		right = "/unignore"
	}
	if p.effectiveAccess() < cfg.AccessLevel(right) {
		notice("Недостаточно прав.")
		return
	}
	args = strings.TrimSpace(args)
	if args == "" {
		notice("Укажите ник.")
		return
	}
	s := h.cfg.Clone()
	if add {
		target := h.findPresenceByNickLocked(args)
		if target == nil {
			notice("Пользователь не найден.")
			return
		}
		if target.effectiveAccess() > cfg.AccessLevel("/ignore") {
			notice("Нельзя игнорировать администраторов чата.")
			return
		}
		found := false
		for _, n := range s.TotalIgnore {
			if strings.EqualFold(n, target.Nick) {
				found = true
				break
			}
		}
		if !found {
			s.TotalIgnore = append(s.TotalIgnore, target.Nick)
		}
	} else {
		if args == "*" {
			s.TotalIgnore = nil
		} else {
			var out []string
			for _, n := range s.TotalIgnore {
				if !strings.EqualFold(n, args) {
					out = append(out, n)
				}
			}
			s.TotalIgnore = out
		}
	}
	if err := h.cfg.Replace(context.Background(), s); err != nil {
		h.log.Warn("save total ignore", "err", err)
		notice("Не удалось сохранить настройки.")
		return
	}
	text := "Тотальный игнор обновлён: " + p.Nick
	if add {
		text = "Новый тотальный игнор: " + args + " (команда " + p.Nick + ")"
	} else if args == "*" {
		text = "Сняты все тотальные игноры (команда " + p.Nick + ")"
	} else {
		text = "Снят тотальный игнор: " + args + " (команда " + p.Nick + ")"
	}
	h.notifyAdminsLocked(10, html.EscapeString(text), text)
	h.logAdmin(context.Background(), p.UserID, p.Nick, "total_ignore", args, text, p.IP)
}

func (h *Hub) handleRoomsLocked(p *Presence, cfg *settings.Settings) {
	rooms := h.listRoomInfosLocked()
	var tb strings.Builder
	tb.WriteString("Комнаты:\n")
	var hb strings.Builder
	hb.WriteString(`<ul class="room-list">`)
	for _, r := range rooms {
		mark := ""
		if r.Name == p.Room {
			mark = " (текущая)"
		}
		fmt.Fprintf(&tb, "#%s — %s%s\n", r.Name, r.Title, mark)
		hb.WriteString("<li>#" + html.EscapeString(r.Name) + " — " + html.EscapeString(r.Title) + mark + "</li>")
	}
	hb.WriteString("</ul>")
	h.noticeLocked(p, hb.String(), tb.String())
}

func (h *Hub) switchRoomLocked(p *Presence, room string) {
	cfg := h.cfg.Get()
	room = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(room), "#"))
	if room == "" || room == p.Room {
		return
	}
	r, err := h.st.GetRoom(context.Background(), room)
	if err != nil {
		h.noticeLocked(p, "Комната не найдена: "+html.EscapeString(room),
			"Комната не найдена: "+room)
		return
	}
	old := p.Room
	p.Room = r.Name
	if err := h.sendInitLocked(p, cfg); err != nil {
		h.log.Warn("send init on room switch", "err", err)
	}
	h.publishJoinPartLocked(p, old, "part", "перешёл в комнату "+r.Name, cfg)
	h.publishJoinPartLocked(p, r.Name, "join", "", cfg)
	h.broadcastUsersLocked(old, cfg)
	h.broadcastUsersLocked(r.Name, cfg)
}

func (h *Hub) sendTextLocked(p *Presence, c *client, raw, kind, to string, clearAway bool) {
	cfg := h.cfg.Get()
	to = strings.TrimSpace(to)
	notice := func(msg string) { h.noticeLocked(p, html.EscapeString(msg), msg) }
	var target *Presence
	if to != "" {
		if !domain.CanUseByMode(cfg.TalkPrivMode, p.Auth, p.Good, p.effectiveAccess()) {
			notice("Вам запрещено писать в приват.")
			return
		}
		target = h.findPresenceByNickLocked(to)
		if target == nil || target.Room != p.Room {
			notice("Сообщение не отправлено, пользователь покинул чат: " + to)
			return
		}
		if target != p && p.effectiveAccess() < cfg.AccessLevel("ignore") &&
			target.Ignore[strings.ToLower(p.Nick)] {
			notice("Сообщение не отправлено, игнор на вас: " + target.Nick)
			return
		}
		kind = "private"
	} else if !domain.CanUseByMode(cfg.TalkMode, p.Auth, p.Good, p.effectiveAccess()) {
		notice("Вам запрещено писать в чат.")
		return
	}
	if isTotalIgnored(cfg, p.Nick) {
		notice("Вы игнорируетесь администратором чата.")
		return
	}
	clean, _ := moderation.CleanMessage(raw, cfg.MsgMaxText)
	if clean == "" {
		notice("Пустое сообщение.")
		return
	}
	translit := resolveTranslit(p.Settings, cfg)
	known := func(word string) bool {
		lw := strings.ToLower(word)
		for _, q := range h.presences {
			if strings.ToLower(q.Nick) == lw {
				return true
			}
		}
		return false
	}
	unlimited := p.effectiveAccess() >= cfg.AccessLevel("msgmaxsmile")
	fc := moderation.FormatConfig{
		MaxText: cfg.MsgMaxText, MaxHTML: cfg.MsgMaxHTML,
		MaxSmiles: cfg.MsgMaxSmiles, MaxURLs: cfg.MsgMaxURLs,
		UnlimitedSmiles: unlimited, ParseURLs: cfg.ParseURLs,
		ParseSmiles: cfg.ParseSmiles, Transliterate: translit, KnownNick: known,
	}
	matN, _ := moderation.MatCount(clean)
	fm, err := moderation.FormatMessage(clean, fc)
	if err != nil {
		if !errors.Is(err, moderation.ErrEmptyMessage) {
			h.log.Warn("format message", "err", err)
		}
		return
	}
	if len(fm.HTML) > cfg.MsgMaxHTML {
		notice("Сообщение не отправлено, большая длина из-за картинок или символов: < > &")
		return
	}
	now := time.Now()
	if clearAway && p.Away != "" {
		p.Away = ""
		h.broadcastUsersLocked(p.Room, cfg)
	}
	p.LastSay = now

	if to != "" {
		h.deliverPrivateLocked(p, target, fm, clean, cfg)
		return
	}
	p.Detector.AddHistory(moderation.MsgRecord{
		At: now, Text: clean, Size: utf8.RuneCountInString(clean),
		Smiles: fm.Smiles, Mat: matN,
	})
	access := p.effectiveAccess()
	checks := []func() *moderation.Detection{
		func() *moderation.Detection { return p.Detector.CheckRep(access, cfg) },
		func() *moderation.Detection { return p.Detector.CheckFlood(access, cfg) },
		func() *moderation.Detection { return p.Detector.CheckChars(clean, access, cfg) },
		func() *moderation.Detection { return p.Detector.CheckCaps(clean, access, cfg) },
	}
	for _, check := range checks {
		d := check()
		if d == nil {
			continue
		}
		if d.UserMessage != "" {
			h.noticeLocked(p, html.EscapeString(d.UserMessage), d.UserMessage)
		}
		if d.Kind == "rep_warn" {
			continue
		}
		if !d.Deliver {
			if d.BanSeconds > 0 {
				h.autoBanAndKickLocked(p, d, cfg)
			}
			return
		}
		if d.BanSeconds > 0 {
			h.deliverPublicLocked(p, kind, fm, clean, cfg)
			h.autoBanAndKickLocked(p, d, cfg)
			return
		}
	}
	h.deliverPublicLocked(p, kind, fm, clean, cfg)
}

func (h *Hub) autoBanAndKickLocked(p *Presence, d *moderation.Detection, cfg *settings.Settings) {
	level := d.BanLevel
	if level <= 0 {
		level = 10
	}
	h.addAutoBan(context.Background(), p.IP, d.BanReason, level, d.BanSeconds)
	text := "Автобан: " + p.Nick + " (" + p.IP + "): " + d.BanReason
	h.notifyAdminsLocked(cfg.AccessLevel("viewaddban"), html.EscapeString(text), text)
	h.logAdmin(context.Background(), p.UserID, p.Nick, "autoban", p.Nick, d.BanReason, p.IP)
	h.removePresenceLocked(p, cfg, d.BanReason, "Вы отключены: "+d.BanReason, "/", false, true)
}

func (h *Hub) deliverPublicLocked(p *Presence, kind string, fm moderation.FormattedMessage, clean string, cfg *settings.Settings) {
	if h.stats != nil {
		h.stats.RecordMessage(time.Now(), false, len(clean), p.UserID, p.Auth)
	}
	meta := messageMeta{
		HTML:        fm.HTML,
		GraphicNick: p.GraphicNick,
		NickStyle:   p.Settings.NickStyle,
		TextStyle:   p.Settings.TextStyle,
		Sex:         p.Sex,
		Auth:        p.Auth,
		Smiles:      fm.Smiles,
	}
	mb, _ := json.Marshal(meta)
	m := &store.Message{
		Room: p.Room, Kind: kind, FromID: p.UserID, FromNick: p.Nick,
		Text: fm.Plain, MetaJSON: string(mb), CreatedAt: time.Now().Unix(),
	}
	if err := h.st.InsertMessage(context.Background(), m); err != nil {
		h.log.Warn("insert public message", "err", err)
	}
	payload, _ := json.Marshal(map[string]any{
		"type": "message", "message": messageViewFromStored(*m, false),
	})
	ignoreLevel := cfg.AccessLevel("ignore")
	senderLower := strings.ToLower(p.Nick)
	senderAccess := p.effectiveAccess()
	for _, q := range h.presences {
		if q.Room != p.Room || q.client == nil {
			continue
		}
		if q != p && senderAccess < ignoreLevel && q.Ignore[senderLower] {
			continue
		}
		q.client.enqueue(payload)
	}
}

func (h *Hub) deliverPrivateLocked(p, target *Presence, fm moderation.FormattedMessage, clean string, cfg *settings.Settings) {
	if h.stats != nil {
		h.stats.RecordMessage(time.Now(), true, len(clean), p.UserID, p.Auth)
	}
	meta := messageMeta{
		HTML:        fm.HTML,
		GraphicNick: p.GraphicNick,
		NickStyle:   p.Settings.NickStyle,
		TextStyle:   p.Settings.TextStyle,
		Sex:         p.Sex,
		Auth:        p.Auth,
		Smiles:      fm.Smiles,
	}
	mb, _ := json.Marshal(meta)
	m := &store.Message{
		Room: p.Room, Kind: "private", FromID: p.UserID, FromNick: p.Nick,
		ToID: target.UserID, ToNick: target.Nick, Text: fm.Plain,
		MetaJSON: string(mb), CreatedAt: time.Now().Unix(),
	}
	if err := h.st.InsertMessage(context.Background(), m); err != nil {
		h.log.Warn("insert private message", "err", err)
	}
	payload, _ := json.Marshal(map[string]any{
		"type": "message", "message": messageViewFromStored(*m, false),
	})
	if p.client != nil {
		p.client.enqueue(payload)
	}
	if target != p && target.client != nil {
		target.client.enqueue(payload)
	}
	h.notifyPrivateViewersLocked(p, target, fm.HTML, fm.Plain, cfg)
}

func (h *Hub) handleIgnoreLocked(p *Presence, nick, action string) {
	cfg := h.cfg.Get()
	notice := func(msg string) { h.noticeLocked(p, html.EscapeString(msg), msg) }
	nick = strings.TrimSpace(nick)
	switch strings.ToLower(action) {
	case "clear":
		p.Ignore = map[string]bool{}
		if p.Auth && p.UserID != nil {
			_ = h.st.ClearIgnores(context.Background(), *p.UserID)
		} else {
			h.persistGuestLocked(p)
		}
	case "add":
		if nick == "" {
			return
		}
		target := h.findPresenceByNickLocked(nick)
		if target == nil {
			notice("Пользователь не найден.")
			return
		}
		key := strings.ToLower(target.Nick)
		if key == strings.ToLower(p.Nick) {
			notice("Не стоит себя игнорировать :)")
			return
		}
		if p.Ignore[key] {
			break
		}
		if cfg.IgnoreMax > 0 && len(p.Ignore) >= cfg.IgnoreMax {
			notice("Достигнут предел игнорируемых ников.")
			return
		}
		p.Ignore[key] = true
		if p.Auth && p.UserID != nil {
			if err := h.st.AddIgnore(context.Background(), *p.UserID, key, time.Now().Unix()); err != nil {
				h.log.Warn("add ignore", "err", err)
			}
		} else {
			h.persistGuestLocked(p)
		}
	case "remove":
		key := strings.ToLower(nick)
		delete(p.Ignore, key)
		if p.Auth && p.UserID != nil {
			_ = h.st.RemoveIgnore(context.Background(), *p.UserID, key)
		} else {
			h.persistGuestLocked(p)
		}
	}
	h.sendIgnoreUpdatedLocked(p)
}

func (h *Hub) sendIgnoreUpdatedLocked(p *Presence) {
	if p.client == nil {
		return
	}
	p.client.enqueueJSON(map[string]any{"type": "ignore_updated", "ignore": sortedIgnore(p.Ignore)})
}

func sortedIgnore(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for n := range m {
		out = append(out, n)
	}
	sortStringsFold(out)
	return out
}

func (h *Hub) persistGuestLocked(p *Presence) {
	gd := domain.GuestSessionData{Settings: &p.Settings, Ignore: sortedIgnore(p.Ignore)}
	b, err := json.Marshal(gd)
	if err != nil {
		return
	}
	if err := h.st.UpdateSessionData(context.Background(), p.SessionID, string(b)); err != nil {
		h.log.Warn("save guest session data", "err", err)
	}
}

func (h *Hub) persistSettingsLocked(p *Presence) {
	if p.Auth && p.UserID != nil {
		if err := h.st.UpdateUserSettingsJSON(context.Background(), *p.UserID, p.Settings.JSON()); err != nil {
			h.log.Warn("save user settings", "err", err)
		}
	} else {
		h.persistGuestLocked(p)
	}
}

func (h *Hub) sendSelfUpdateLocked(p *Presence, cfg *settings.Settings) {
	if p.client == nil {
		return
	}
	data, err := json.Marshal(map[string]any{"type": "self_update", "self": p.selfInfo(cfg)})
	if err == nil {
		p.client.enqueue(data)
	}
}

func (h *Hub) setStatusLocked(p *Presence, index int) {
	cfg := h.cfg.Get()
	if index < 0 || index >= len(cfg.Statuses) {
		h.noticeLocked(p, "Недопустимый статус.", "Недопустимый статус.")
		return
	}
	p.StatusIndex = index
	p.MyStatus = ""
	p.Settings.StatusIndex = index
	p.Settings.MyStatus = ""
	if p.Invisible {
		p.Invisible = false
		p.Settings.Invisible = false
		h.noticeLocked(p, "Невидимка снята после смены статуса.", "Невидимка снята после смены статуса.")
	}
	h.persistSettingsLocked(p)
	h.broadcastUsersLocked(p.Room, cfg)
	h.sendSelfUpdateLocked(p, cfg)
}

func (h *Hub) setMyStatusLocked(p *Presence, text string) {
	cfg := h.cfg.Get()
	if p.effectiveAccess() < cfg.AccessLevel("my_status") {
		h.noticeLocked(p, "Недостаточно прав для личного статуса.", "Недостаточно прав для личного статуса.")
		return
	}
	text = strings.TrimSpace(text)
	r := []rune(text)
	if len(r) > 200 {
		text = string(r[:200])
	}
	p.MyStatus = text
	p.Settings.MyStatus = text
	if p.Invisible {
		p.Invisible = false
		p.Settings.Invisible = false
		h.noticeLocked(p, "Невидимка снята после смены личного статуса.", "Невидимка снята после смены личного статуса.")
	}
	h.persistSettingsLocked(p)
	h.broadcastUsersLocked(p.Room, cfg)
	h.sendSelfUpdateLocked(p, cfg)
}
