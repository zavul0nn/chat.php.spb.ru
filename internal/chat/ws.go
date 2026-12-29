package chat

import (
	"context"
	"encoding/json"
	"errors"
	"html"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"chat.php.spb/internal/domain"
	"chat.php.spb/internal/moderation"
	"chat.php.spb/internal/settings"
	"chat.php.spb/internal/store"
)

type client struct {
	hub       *Hub
	presence  *Presence
	conn      *websocket.Conn
	send      chan []byte
	done      chan struct{}
	closeOnce sync.Once
	sessionID string
	ip        string
}

func newClient(h *Hub, p *Presence, conn *websocket.Conn, sessionID, ip string) *client {
	return &client{
		hub: h, presence: p, conn: conn,
		send: make(chan []byte, 256), done: make(chan struct{}),
		sessionID: sessionID, ip: ip,
	}
}

func (c *client) enqueue(data []byte) bool {
	select {
	case <-c.done:
		return false
	default:
	}
	select {
	case c.send <- data:
		return true
	case <-c.done:
		return false
	default:
		// Slow client: drop the connection. The reader will notice and clean up.
		c.closeNow()
		return false
	}
}

func (c *client) enqueueJSON(v any) bool {
	b, err := json.Marshal(v)
	if err != nil {
		return false
	}
	return c.enqueue(b)
}

func (c *client) runWriter(ctx context.Context) {
	for {
		select {
		case <-c.done:
			return
		case data := <-c.send:
			wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			err := c.conn.Write(wctx, websocket.MessageText, data)
			cancel()
			if err != nil {
				c.closeNow()
				return
			}
		}
	}
}

func (c *client) closeNow() {
	c.closeOnce.Do(func() {
		close(c.done)
		_ = c.conn.CloseNow()
	})
}

func (c *client) closeWith(code websocket.StatusCode, reason string) {
	c.closeOnce.Do(func() {
		close(c.done)
		_ = c.conn.Close(code, reason)
	})
}

func (h *Hub) checkOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	return strings.EqualFold(u.Host, r.Host)
}

// ServeWS upgrades the HTTP request to a WebSocket and runs the chat
// connection. The caller has already loaded the session and optional user.
func (h *Hub) ServeWS(w http.ResponseWriter, r *http.Request, sess *store.Session, user *store.User, ip, requestedRoom string) {
	if !h.checkOrigin(r) {
		http.Error(w, "forbidden origin", http.StatusForbidden)
		return
	}
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		h.log.Warn("websocket accept", "err", err)
		return
	}
	h.ServeConn(r.Context(), conn, sess, user, ip, r.UserAgent(), requestedRoom)
}

// ServeConn runs one chat connection. It validates the identity (session or
// guest nick), enforces bans/limits/modes, registers the presence and then
// reads client messages until the connection closes.
func (h *Hub) ServeConn(reqCtx context.Context, conn *websocket.Conn, sess *store.Session, user *store.User, ip, ua, requestedRoom string) {
	conn.SetReadLimit(512 * 1024)
	baseCtx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cfg := h.cfg.Get()
	releaseIP, limErr := h.acquireIP(ip, cfg)
	if limErr != "" {
		h.rejectConn(conn, limErr)
		return
	}
	defer releaseIP()

	host := moderation.ResolveHost(ip)
	now := time.Now()
	auth := sess != nil && sess.Auth && user != nil
	nick := ""
	var uid *int64
	access, good := 0, 0
	profile := domain.DefaultProfile()
	us := domain.DefaultUserSettings(cfg)
	ignores := map[string]bool{}
	var guestSessionData domain.GuestSessionData

	if auth {
		nick = strings.TrimSpace(user.Nick)
		id := user.ID
		uid = &id
		access = user.Access
		if h.ownerNick != "" && strings.EqualFold(nick, h.ownerNick) {
			access = 1000
		} else if user.AdminBlocked {
			access = 0
		}
		good = user.Good
		profile = domain.LoadProfile(user.ProfileJSON)
		us = domain.LoadUserSettings(user.SettingsJSON, cfg)
		// Rights are enforced when settings are saved; on load keep values an
		// administrator may have set via usersetup even above the user's level.
		domain.SanitizeUserSettings(&us, 1000, cfg)
		if list, err := h.st.ListIgnores(reqCtx, user.ID); err == nil {
			for _, it := range list {
				ignores[strings.ToLower(it.TargetNick)] = true
			}
		}
	} else if sess != nil && !sess.Auth && strings.TrimSpace(sess.Nick) != "" {
		nick = strings.TrimSpace(sess.Nick)
		if sess.DataJSON != "" {
			_ = json.Unmarshal([]byte(sess.DataJSON), &guestSessionData)
		}
		if guestSessionData.Settings != nil {
			us = *guestSessionData.Settings
		}
		domain.SanitizeUserSettings(&us, 0, cfg)
		for _, n := range guestSessionData.Ignore {
			ignores[strings.ToLower(n)] = true
		}
	} else {
		h.rejectConn(conn, "Вы не вошли в чат.")
		return
	}
	if us.StatusIndex < 0 || us.StatusIndex >= len(cfg.Statuses) {
		us.StatusIndex = 0
	}
	if !auth {
		if err := domain.ValidateNick(nick, cfg); err != nil {
			h.recordJoin(reqCtx, nick, uid, false, 0, ip, host, requestedRoom, "rejected", "nick_invalid", ua)
			h.rejectConn(conn, err.Error())
			return
		}
		if _, err := h.st.GetUserByNick(reqCtx, nick); err == nil {
			h.recordJoin(reqCtx, nick, uid, false, 0, ip, host, requestedRoom, "rejected", "nick_registered", ua)
			h.rejectConn(conn, "Этот ник зарегистрирован. Войдите с паролем.")
			return
		} else if !errors.Is(err, store.ErrNotFound) {
			h.log.Warn("check registered nick", "err", err)
		}
		profile.Sex = 0
	}

	fail := func(msg, result, reason string) {
		h.recordJoin(reqCtx, nick, uid, auth, access, ip, host, requestedRoom, result, reason, ua)
		h.rejectConn(conn, msg)
	}

	if auth && user.IsBanned {
		fail("Ваш аккаунт заблокирован: "+user.BanReason, "banned", "account_banned")
		return
	}

	ban, err := moderation.FindBan(reqCtx, h.st,
		moderation.BanCandidate{Nick: nick, IP: ip, Host: host, Access: access, Authenticated: auth},
		now.Unix())
	if err != nil {
		h.log.Warn("find ban", "err", err)
	}
	if ban != nil {
		if access >= cfg.AccessLevel("antiban") {
			msg := "BAN: вход сквозь бан: " + html.EscapeString(nick) + " (" + html.EscapeString(ip) + ")"
			h.notifyAdmins(cfg.AccessLevel("viewadminban"), msg, msg)
			h.logAdmin(reqCtx, uid, nick, "ban_bypass", nick, ban.Reason, ip)
		} else {
			msg := "Вход сквозь бан: " + html.EscapeString(nick) + " (" + html.EscapeString(ip) + "), причина: " + html.EscapeString(ban.Reason)
			h.notifyAdmins(cfg.AccessLevel("viewuserban"), msg, msg)
			fail("Вы не можете войти в чат, т.к. были отключены администратором чата. Причина: "+ban.Reason,
				"banned", "ban:"+ban.Reason)
			return
		}
	}

	if access == 0 {
		if domain.BadNickMatch(cfg.BadNicks, nick) {
			seconds := cfg.BadNickBanMinutes * 60
			h.addAutoBan(reqCtx, ip, "badnick - "+nick, 20, seconds)
			msg := "BAN: недопустимый ник " + html.EscapeString(nick) + " (" + html.EscapeString(ip) + ")"
			h.notifyAdmins(cfg.AccessLevel("viewaddban"), msg, msg)
			fail("Выбранный вами ник недопустим в этом чате. За попытку занять данный ник вы отключены на некоторое время.",
				"rejected", "badnick")
			return
		}
		if access < cfg.MatNickAdminLevel {
			if n, words := moderation.MatCount(nick); n > 0 {
				h.addAutoBan(reqCtx, ip, "мат в нике - "+nick, 10, cfg.MatNickBanSeconds)
				msg := "BAN: мат в нике " + html.EscapeString(nick) + ": " + html.EscapeString(strings.Join(words, ","))
				h.notifyAdmins(cfg.AccessLevel("viewaddban"), msg, msg)
				fail("Ваш ник содержит недопустимые слова. Вы отключены на некоторое время.", "rejected", "matnick")
				return
			}
		}
	}

	if auth && access == 0 && good == 3 {
		fail("Вы заблокированы модератором чата.", "rejected", "good_blocked")
		return
	}
	if !domain.CanUseByMode(cfg.JoinMode, auth, good, access) {
		fail("Вход в чат запрещён настройками чата.", "rejected", "join_mode")
		return
	}

	h.mu.Lock()
	total := len(h.presences)
	if cfg.OnlineLimit < 0 || (cfg.OnlineLimit > 0 && total >= cfg.OnlineLimit) {
		if access < cfg.AccessLevel("limitadm") {
			h.mu.Unlock()
			fail("Чат переполнен. Попробуйте зайти позже.", "rejected", "limit")
			return
		}
	}
	key := domain.CanonicalNick(nick)
	existing := h.presences[key]
	isNew := false
	var p *Presence
	if existing != nil {
		sameUser := auth && existing.Auth && existing.UserID != nil && uid != nil && *existing.UserID == *uid
		sameSession := !auth && !existing.Auth && existing.SessionID == sess.ID
		if sameUser || sameSession {
			p = existing
			oldClient := p.client
			if oldClient != nil {
				h.sendKicked(oldClient, "Чат уже открыт в другом окне.", "", false)
			}
			p.client = nil
			p.lostGen++
		} else if auth {
			h.removePresenceLocked(existing, cfg,
				"Kick (Nick collision with register user '"+nick+"')",
				"Вас вытеснил зарегистрированный пользователь с ником "+nick+".", "/", false, true)
		} else {
			h.mu.Unlock()
			fail("Ник уже занят или слишком похож на уже занятый ник.", "rejected", "nick_busy")
			return
		}
	}
	prevRoom := ""
	if p == nil {
		p = &Presence{Key: key}
		isNew = true
	} else {
		prevRoom = p.Room
	}
	room := strings.ToLower(strings.TrimSpace(requestedRoom))
	if room == "" {
		if !isNew && p.Room != "" {
			room = p.Room
		} else {
			room = cfg.DefaultRoom
		}
	}
	if _, err := h.st.GetRoom(reqCtx, room); err != nil {
		room = cfg.DefaultRoom
		if _, err2 := h.st.GetRoom(reqCtx, room); err2 != nil {
			room = "main"
		}
	}

	p.hub = h
	p.Key = key
	p.Nick = nick
	p.UserID = uid
	p.Auth = auth
	p.Good = good
	p.Access = access
	p.TempAccess = 0
	p.Sex = profile.Sex
	p.GraphicNick = ""
	p.MuteUntil = 0
	p.ViewPrivate = false
	if until, err := h.st.GetMuteUntil(reqCtx, muteKeyForPresence(p)); err == nil {
		p.MuteUntil = until
	} else {
		h.log.Warn("load mute", "nick", nick, "err", err)
	}
	if auth && user != nil {
		if gn, err := h.st.GetGraphicNick(reqCtx, user.ID); err == nil {
			p.GraphicNick = GraphicNickURL(user.ID, gn.UpdatedAt)
		} else if !errors.Is(err, store.ErrNotFound) {
			h.log.Warn("load graphic nick", "nick", nick, "err", err)
		}
	}
	p.Settings = us
	p.Invisible = us.Invisible && access >= cfg.AccessLevel("invisible")
	p.Settings.Invisible = p.Invisible
	p.Profile = profile
	p.Ignore = ignores
	p.StatusIndex = us.StatusIndex
	p.MyStatus = us.MyStatus
	p.IP = ip
	p.Host = host
	p.UserAgent = ua
	p.SessionID = sess.ID
	p.Room = room
	if isNew || p.JoinedAt.IsZero() {
		p.JoinedAt = now
	}
	if isNew || p.LastSay.IsZero() {
		p.LastSay = now
	}
	if isNew {
		p.Away = ""
	}
	h.flushPresenceOnlineLocked(p, now)
	c := newClient(h, p, conn, sess.ID, ip)
	p.client = c
	h.presences[key] = p
	if h.stats != nil {
		h.stats.SetPeakOnline(now, len(h.presences))
	}
	go c.runWriter(baseCtx)

	if err := h.sendInitLocked(p, cfg); err != nil {
		h.log.Error("send init", "err", err)
	}
	if isNew {
		h.publishJoinPartLocked(p, room, "join", "", cfg)
		h.broadcastUsersLocked(room, cfg)
	} else if prevRoom != "" && prevRoom != room {
		h.publishJoinPartLocked(p, prevRoom, "part", "перешёл в комнату "+room, cfg)
		h.publishJoinPartLocked(p, room, "join", "", cfg)
		h.broadcastUsersLocked(prevRoom, cfg)
		h.broadcastUsersLocked(room, cfg)
	} else {
		h.broadcastUsersLocked(room, cfg)
	}
	h.mu.Unlock()

	if isNew {
		h.recordJoin(reqCtx, nick, uid, auth, access, ip, host, room, "ok", "", ua)
	}
	if auth {
		if err := h.st.UpdateUserLastIPHost(reqCtx, user.ID, ip, host); err != nil {
			h.log.Warn("update last ip/host", "err", err)
		}
	}
	_ = guestSessionData

	readTimeout := time.Duration(cfg.PingIntervalSeconds*6) * time.Second
	if readTimeout < 45*time.Second {
		readTimeout = 45 * time.Second
	}
	defer func() {
		c.closeNow()
		h.disconnect(p, c)
	}()
	for {
		rctx, rcancel := context.WithTimeout(baseCtx, readTimeout)
		typ, data, err := conn.Read(rctx)
		rcancel()
		if err != nil {
			return
		}
		if typ != websocket.MessageText {
			continue
		}
		h.handleIncoming(p, c, data)
	}
}

var _ = settings.ModeEveryone
