package chat

import (
	"context"
	"encoding/json"
	"errors"
	"html"
	"log/slog"
	"math/rand/v2"
	"net"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"chat.php.spb/internal/domain"
	"chat.php.spb/internal/moderation"
	"chat.php.spb/internal/settings"
	"chat.php.spb/internal/stats"
	"chat.php.spb/internal/store"
)

const ServerVersion = "0.1.0-dev"

type Hub struct {
	st  *store.Store
	cfg *settings.Manager
	log *slog.Logger

	mu        sync.Mutex
	presences map[string]*Presence // canonical nick key -> presence

	ipMu    sync.Mutex
	ipState map[string]*ipState

	startedAt     time.Time
	lastTopicPush time.Time

	pingRounds map[string]*pingRound
	ownerNick  string
	stats      *stats.Manager
}

type pingRound struct {
	requester *Presence
	started   time.Time
	results   map[string]int64
}

type Presence struct {
	hub *Hub

	Key         string
	Nick        string
	GraphicNick string
	UserID      *int64
	Auth        bool
	Good        int
	Access      int
	TempAccess  int
	Sex         int
	Room        string
	IP          string
	Host        string
	UserAgent   string
	SessionID   string
	JoinedAt    time.Time
	StatsAt     time.Time
	LastSay     time.Time
	Away        string
	StatusIndex int
	MyStatus    string
	Settings    domain.UserSettings
	Profile     domain.Profile
	Ignore      map[string]bool
	MuteUntil   int64
	Invisible   bool
	ViewPrivate bool

	client   *client
	lostGen  int64
	bot      bool
	Detector moderation.DetectorState
}

type ipState struct {
	active       int
	attempts     []time.Time
	blockedUntil time.Time
}

func NewHub(st *store.Store, cfg *settings.Manager, log *slog.Logger) *Hub {
	return &Hub{
		st:         st,
		cfg:        cfg,
		log:        log,
		presences:  map[string]*Presence{},
		ipState:    map[string]*ipState{},
		startedAt:  time.Now(),
		pingRounds: map[string]*pingRound{},
	}
}

// SetStats attaches the statistics manager. It must be called before the hub
// starts accepting connections.
func (h *Hub) SetStats(m *stats.Manager) { h.stats = m }

// SetOwnerNick configures the owner account, which always has level 1000.
func (h *Hub) SetOwnerNick(nick string) { h.ownerNick = strings.TrimSpace(nick) }

func (p *Presence) effectiveAccess() int {
	if p.hub != nil && p.Auth && p.hub.ownerNick != "" && strings.EqualFold(p.Nick, p.hub.ownerNick) {
		return 1000
	}
	if p.TempAccess > p.Access {
		return p.TempAccess
	}
	return p.Access
}

func (p *Presence) statusText(cfg *settings.Settings) string {
	if p.MyStatus != "" {
		return p.MyStatus
	}
	if p.StatusIndex >= 0 && p.StatusIndex < len(cfg.Statuses) {
		return cfg.Statuses[p.StatusIndex]
	}
	return ""
}

func (p *Presence) brief() UserBrief {
	return UserBrief{
		Nick:        p.Nick,
		GraphicNick: p.GraphicNick,
		Sex:         p.Sex,
		Auth:        p.Auth,
		NickStyle:   p.Settings.NickStyle,
		TextStyle:   p.Settings.TextStyle,
	}
}

func (p *Presence) userInfo(cfg *settings.Settings, includeSensitive bool) UserInfo {
	ui := UserInfo{
		Nick:        p.Nick,
		GraphicNick: p.GraphicNick,
		Auth:        p.Auth,
		Sex:         p.Sex,
		Access:      p.effectiveAccess(),
		StatusIndex: p.StatusIndex,
		Status:      p.statusText(cfg),
		MyStatus:    p.MyStatus,
		Away:        p.Away,
		LastSay:     p.LastSay.Unix(),
		JoinAt:      p.JoinedAt.Unix(),
		Lost:        p.client == nil,
		NickStyle:   p.Settings.NickStyle,
		TextStyle:   p.Settings.TextStyle,
		Room:        p.Room,
	}
	if includeSensitive {
		ui.IP = p.IP
		ui.Host = p.Host
	}
	return ui
}

func (p *Presence) selfInfo(cfg *settings.Settings) *SelfInfo {
	ui := p.userInfo(cfg, true)
	ign := make([]string, 0, len(p.Ignore))
	for n := range p.Ignore {
		ign = append(ign, n)
	}
	sort.Strings(ign)
	self := &SelfInfo{
		UserInfo:   ui,
		TempAccess: p.TempAccess,
		Ignore:     ign,
		Settings:   p.Settings,
		Profile:    p.Profile,
	}
	if p.UserID != nil {
		self.UserID = *p.UserID
	}
	return self
}

func (h *Hub) listRoomInfosLocked() []RoomInfo {
	rooms, err := h.st.ListRooms(context.Background())
	if err != nil {
		h.log.Warn("list rooms", "err", err)
		return nil
	}
	out := make([]RoomInfo, 0, len(rooms))
	for _, r := range rooms {
		out = append(out, roomInfoFromStore(r))
	}
	return out
}

func roomInfoFromStore(r store.Room) RoomInfo {
	return RoomInfo{
		Name:           r.Name,
		Title:          r.Title,
		Description:    r.Description,
		TopicHTML:      r.TopicHTML,
		TopicText:      r.TopicText,
		TopicAuthor:    r.TopicAuthor,
		TopicUpdatedAt: r.TopicUpdatedAt,
	}
}

func (h *Hub) userListLocked(room string, viewerAccess int, cfg *settings.Settings, allRooms bool) []UserInfo {
	includeSensitive := viewerAccess >= cfg.AccessLevel("ip")
	out := make([]UserInfo, 0, len(h.presences))
	for _, p := range h.presences {
		if p.Invisible {
			continue
		}
		if !allRooms && p.Room != room {
			continue
		}
		out = append(out, p.userInfo(cfg, includeSensitive))
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Nick) < strings.ToLower(out[j].Nick)
	})
	return out
}

func (h *Hub) broadcastUsersLocked(room string, cfg *settings.Settings) {
	if room == "" {
		return
	}
	ipLevel := cfg.AccessLevel("ip")
	normal, _ := json.Marshal(map[string]any{
		"type": "users", "room": room, "users": h.userListLocked(room, 0, cfg, false),
	})
	admin, _ := json.Marshal(map[string]any{
		"type": "users", "room": room, "users": h.userListLocked(room, ipLevel, cfg, false),
	})
	for _, p := range h.presences {
		if p.Room != room || p.client == nil {
			continue
		}
		if p.effectiveAccess() >= ipLevel {
			p.client.enqueue(admin)
		} else {
			p.client.enqueue(normal)
		}
	}
}

func (h *Hub) noticeLocked(p *Presence, htmlText, text string) {
	if p == nil || p.client == nil {
		return
	}
	payload, _ := json.Marshal(map[string]any{
		"type": "notice", "html": htmlText, "text": text, "ts": time.Now().Unix(),
	})
	p.client.enqueue(payload)
}

func (h *Hub) notifyAdminsLocked(minAccess int, htmlText, text string) {
	payload, _ := json.Marshal(map[string]any{
		"type": "notice", "html": htmlText, "text": text,
		"admin": true, "ts": time.Now().Unix(),
	})
	for _, p := range h.presences {
		if p.client != nil && p.effectiveAccess() >= minAccess {
			p.client.enqueue(payload)
		}
	}
}

func (h *Hub) notifyAdmins(minAccess int, htmlText, text string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.notifyAdminsLocked(minAccess, htmlText, text)
}

// NotifyStaff sends an admin-only notice to all online users whose effective
// access is at least minAccess. The plain text is escaped for the HTML field.
func (h *Hub) NotifyStaff(minAccess int, text string) {
	if h == nil || text == "" {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.notifyAdminsLocked(minAccess, html.EscapeString(text), text)
}

func (h *Hub) broadcastNoticeLocked(room, htmlText, text string, minAccess int) {
	payload, _ := json.Marshal(map[string]any{
		"type": "notice", "html": htmlText, "text": text, "ts": time.Now().Unix(),
	})
	for _, p := range h.presences {
		if p.client == nil {
			continue
		}
		if room != "" && p.Room != room {
			continue
		}
		if p.effectiveAccess() < minAccess {
			continue
		}
		p.client.enqueue(payload)
	}
}

func messageViewFromStored(m store.Message, includeHost bool) *MessageView {
	var meta messageMeta
	_ = json.Unmarshal([]byte(m.MetaJSON), &meta)
	v := &MessageView{
		ID:    m.ID,
		Kind:  m.Kind,
		TS:    m.CreatedAt,
		Room:  m.Room,
		Text:  m.Text,
		HTML:  meta.HTML,
		Music: meta.Music,
	}
	if m.FromNick != "" {
		v.From = &UserBrief{
			Nick:        m.FromNick,
			GraphicNick: meta.GraphicNick,
			Sex:         meta.Sex,
			Auth:        meta.Auth,
			NickStyle:   meta.NickStyle,
			TextStyle:   meta.TextStyle,
		}
	}
	if m.Kind == "private" && m.ToNick != "" {
		v.To = &UserBrief{Nick: m.ToNick}
	}
	if m.Kind == "join" || m.Kind == "part" {
		v.Phrase = m.Text
		v.Text = strings.ReplaceAll(m.Text, "{@nick}", m.FromNick)
		v.Reason = meta.Reason
		if includeHost {
			v.Host = meta.Host
		}
	}
	return v
}

func (h *Hub) historyLocked(p *Presence, cfg *settings.Settings) []MessageView {
	msgs, err := h.st.LastMessages(context.Background(), p.Room, cfg.HistorySize)
	if err != nil {
		h.log.Warn("load history", "err", err)
		return nil
	}
	includeHost := p.effectiveAccess() >= cfg.AccessLevel("ip")
	out := make([]MessageView, 0, len(msgs))
	for _, m := range msgs {
		if m.Kind == "private" &&
			!strings.EqualFold(m.FromNick, p.Nick) && !strings.EqualFold(m.ToNick, p.Nick) {
			continue
		}
		out = append(out, *messageViewFromStored(m, includeHost))
	}
	return out
}

func (h *Hub) buildInitLocked(p *Presence, cfg *settings.Settings) ([]byte, error) {
	rooms := h.listRoomInfosLocked()
	room := RoomInfo{Name: p.Room, Title: p.Room}
	for _, r := range rooms {
		if r.Name == p.Room {
			room = r
			break
		}
	}
	init := InitPayload{
		Type:      "init",
		Self:      p.selfInfo(cfg),
		Room:      room,
		Rooms:     rooms,
		Users:     h.userListLocked(p.Room, p.effectiveAccess(), cfg, false),
		History:   h.historyLocked(p, cfg),
		Config:    buildClientConfig(cfg),
		ServerNow: time.Now().Unix(),
	}
	return json.Marshal(init)
}

func (h *Hub) sendInitLocked(p *Presence, cfg *settings.Settings) error {
	if p.client == nil {
		return nil
	}
	data, err := h.buildInitLocked(p, cfg)
	if err != nil {
		return err
	}
	p.client.enqueue(data)
	return nil
}

func choosePhrase(list []string, fallback string) string {
	if len(list) == 0 {
		return fallback
	}
	return list[rand.IntN(len(list))]
}

func joinPhrase(cfg *settings.Settings, p *Presence) string {
	if p.Auth {
		if p.Sex == 1 {
			return choosePhrase(cfg.JoinPhrasesMale, "к нам пришел {@nick}")
		}
		if p.Sex == 2 {
			return choosePhrase(cfg.JoinPhrasesFemale, "к нам пришла {@nick}")
		}
	}
	return choosePhrase(cfg.JoinPhrasesUser, "к нам приходит {@nick}")
}

func partPhrase(cfg *settings.Settings, p *Presence) string {
	if p.Auth {
		if p.Sex == 1 {
			return choosePhrase(cfg.PartPhrasesMale, "{@nick} ушел")
		}
		if p.Sex == 2 {
			return choosePhrase(cfg.PartPhrasesFemale, "{@nick} ушла")
		}
	}
	return choosePhrase(cfg.PartPhrasesUser, "{@nick} уходит")
}

func (h *Hub) publishJoinPartLocked(p *Presence, room, kind, reason string, cfg *settings.Settings) {
	if p.Invisible {
		return
	}
	if room == "" {
		room = p.Room
	}
	phrase := joinPhrase(cfg, p)
	if kind == "part" {
		phrase = partPhrase(cfg, p)
	}
	meta := messageMeta{
		NickStyle:   p.Settings.NickStyle,
		TextStyle:   p.Settings.TextStyle,
		GraphicNick: p.GraphicNick,
		Host:        p.Host,
		Sex:         p.Sex,
		Auth:        p.Auth,
		Reason:      reason,
	}
	mb, _ := json.Marshal(meta)
	m := &store.Message{
		Room:      room,
		Kind:      kind,
		FromID:    p.UserID,
		FromNick:  p.Nick,
		Text:      phrase,
		MetaJSON:  string(mb),
		CreatedAt: time.Now().Unix(),
	}
	if err := h.st.InsertMessage(context.Background(), m); err != nil {
		h.log.Warn("insert join/part message", "err", err)
	}
	withHost, _ := json.Marshal(map[string]any{
		"type": "message", "message": messageViewFromStored(*m, true),
	})
	withoutHost, _ := json.Marshal(map[string]any{
		"type": "message", "message": messageViewFromStored(*m, false),
	})
	ipLevel := cfg.AccessLevel("ip")
	for _, q := range h.presences {
		if q.Room != room || q.client == nil {
			continue
		}
		if q.effectiveAccess() >= ipLevel {
			q.client.enqueue(withHost)
		} else {
			q.client.enqueue(withoutHost)
		}
	}
}

func (h *Hub) recordJoin(ctx context.Context, nick string, uid *int64, auth bool, access int, ip, host, room, result, reason, ua string) {
	if room == "" {
		room = h.cfg.Get().DefaultRoom
		if room == "" {
			room = "main"
		}
	}
	if len(ua) > 300 {
		ua = ua[:300]
	}
	rec := &store.JoinRecord{
		CreatedAt: time.Now().Unix(), Nick: nick, UserID: uid, Registered: auth,
		Access: access, IP: ip, Host: host, Room: room, Result: result,
		Reason: reason, UserAgent: ua,
	}
	if err := h.st.InsertJoinRecord(ctx, rec); err != nil {
		h.log.Warn("insert join log", "err", err)
	}
	if result == "ok" && h.stats != nil {
		h.stats.RecordJoin(time.Now(), auth, uid)
	}
}

func (h *Hub) upsertBanSafe(ctx context.Context, ban *store.Ban) (bool, error) {
	existing, err := h.st.GetBanByMask(ctx, ban.Nick, ban.Access, ban.Host)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return false, err
	}
	if existing != nil && existing.BanLevel > ban.BanLevel {
		return false, nil
	}
	_, err = h.st.UpsertBan(ctx, ban)
	return err == nil, err
}

func (h *Hub) addAutoBan(ctx context.Context, ip, reason string, level, seconds int) {
	if seconds <= 0 || ip == "" {
		return
	}
	now := time.Now()
	ban := &store.Ban{
		Nick: "*", Access: "*", Host: ip, BanLevel: level,
		Reason: reason, CreatedBy: "server", CreatedAt: now.Unix(),
		ExpiresAt: now.Add(time.Duration(seconds) * time.Second).Unix(),
	}
	inserted, err := h.upsertBanSafe(ctx, ban)
	if err != nil {
		h.log.Warn("add auto ban", "err", err)
	} else if inserted && h.stats != nil {
		h.stats.RecordBan(now)
	}
	_ = h.st.InsertAdminLog(ctx, &store.AdminLogEntry{
		CreatedAt: now.Unix(), AdminNick: "server", Action: "autoban",
		Target: ip, Details: reason,
	})
}

func (h *Hub) logAdmin(ctx context.Context, adminID *int64, adminNick, action, target, details, ip string) {
	_ = h.st.InsertAdminLog(ctx, &store.AdminLogEntry{
		CreatedAt: time.Now().Unix(), AdminID: adminID, AdminNick: adminNick,
		Action: action, Target: target, Details: details, IP: ip,
	})
}

func (h *Hub) findPresenceByNickLocked(nick string) *Presence {
	ln := strings.ToLower(strings.TrimSpace(nick))
	for _, p := range h.presences {
		if strings.ToLower(p.Nick) == ln {
			return p
		}
	}
	return nil
}

func (h *Hub) rejectConn(conn *websocket.Conn, msg string) {
	b, _ := json.Marshal(map[string]any{"type": "error", "message": msg, "fatal": true})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = conn.Write(ctx, websocket.MessageText, b)
	_ = conn.Close(websocket.StatusPolicyViolation, "rejected")
}

func (h *Hub) sendKicked(c *client, message, redirect string, reconnect bool) {
	if c == nil {
		return
	}
	b, _ := json.Marshal(map[string]any{
		"type": "kicked", "message": message, "redirect": redirect, "reconnect": reconnect,
	})
	if c.enqueue(b) {
		time.AfterFunc(150*time.Millisecond, c.closeNow)
	}
}

// removePresenceLocked removes p from the hub, tells its client (if any) and
// optionally publishes a part event. The hub lock must be held.
func (h *Hub) removePresenceLocked(p *Presence, cfg *settings.Settings, partReason, kickMessage, redirect string, reconnect, broadcastPart bool) {
	if p == nil || h.presences[p.Key] != p {
		return
	}
	h.flushPresenceOnlineLocked(p, time.Now())
	delete(h.presences, p.Key)
	p.lostGen++
	c := p.client
	p.client = nil
	if c != nil {
		h.sendKicked(c, kickMessage, redirect, reconnect)
	}
	if broadcastPart {
		h.publishJoinPartLocked(p, p.Room, "part", partReason, cfg)
	}
	h.broadcastUsersLocked(p.Room, cfg)
}

// flushPresenceOnlineLocked adds the time the presence spent connected since
// the previous accounting point. A lost presence is not counted while
// disconnected. The hub lock must be held.
func (h *Hub) flushPresenceOnlineLocked(p *Presence, now time.Time) {
	if p == nil {
		return
	}
	if h.stats != nil && p.client != nil && !p.StatsAt.IsZero() {
		if secs := int64(now.Sub(p.StatsAt).Seconds()); secs > 0 {
			h.stats.AddOnlineSeconds(now, p.UserID, p.Auth, secs)
		}
	}
	p.StatsAt = now
}

func (h *Hub) flushOnlineStats() {
	now := time.Now()
	h.mu.Lock()
	for _, p := range h.presences {
		h.flushPresenceOnlineLocked(p, now)
	}
	h.mu.Unlock()
}

func (h *Hub) acquireIP(ip string, cfg *settings.Settings) (func(), string) {
	if ip == "" || isLoopback(ip) {
		return func() {}, ""
	}
	h.ipMu.Lock()
	defer h.ipMu.Unlock()
	now := time.Now()
	e := h.ipState[ip]
	if e == nil {
		e = &ipState{}
		h.ipState[ip] = e
	}
	if now.Before(e.blockedUntil) {
		return nil, "Слишком много подключений с вашего IP. Попробуйте позже."
	}
	cutoff := now.Add(-time.Minute)
	keep := e.attempts[:0]
	for _, t := range e.attempts {
		if t.After(cutoff) {
			keep = append(keep, t)
		}
	}
	e.attempts = keep
	if e.active >= cfg.MaxConnectionsPerIP || len(e.attempts) >= cfg.ConnectionsPerMinute {
		e.blockedUntil = now.Add(time.Duration(cfg.IPBlockSeconds) * time.Second)
		e.attempts = nil
		return nil, "Слишком много подключений с вашего IP. Попробуйте позже."
	}
	e.active++
	e.attempts = append(e.attempts, now)
	return func() {
		h.ipMu.Lock()
		if e.active > 0 {
			e.active--
		}
		h.ipMu.Unlock()
	}, ""
}

func isLoopback(ip string) bool {
	v := net.ParseIP(ip)
	return v != nil && v.IsLoopback()
}

func (h *Hub) disconnect(p *Presence, c *client) {
	h.mu.Lock()
	if h.presences[p.Key] != p || p.client != c {
		h.mu.Unlock()
		return
	}
	now := time.Now()
	h.flushPresenceOnlineLocked(p, now)
	p.client = nil
	p.lostGen++
	gen := p.lostGen
	cfg := h.cfg.Get()
	h.broadcastUsersLocked(p.Room, cfg)
	h.mu.Unlock()

	time.AfterFunc(time.Duration(cfg.LeaveTimeoutSeconds)*time.Second, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if h.presences[p.Key] != p || p.client != nil || p.lostGen != gen {
			return
		}
		cfg := h.cfg.Get()
		h.removePresenceLocked(p, cfg, "Connection lost", "", "", false, true)
	})
}

// Public helpers used by HTTP handlers.

func (h *Hub) OnlineNicks() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]string, 0, len(h.presences))
	for _, p := range h.presences {
		if p.Invisible {
			continue
		}
		out = append(out, p.Nick)
	}
	sort.Strings(out)
	return out
}

func (h *Hub) OnlineSnapshot() []UserInfo {
	h.mu.Lock()
	defer h.mu.Unlock()
	cfg := h.cfg.Get()
	return h.userListLocked("", 1000, cfg, true)
}

// PrivateViewerState reports how many live presences the account has and
// whether any of them currently mirrors private messages.
func (h *Hub) PrivateViewerState(userID int64) (online int, viewing bool) {
	if h == nil {
		return 0, false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, p := range h.presences {
		if !p.Auth || p.UserID == nil || *p.UserID != userID {
			continue
		}
		if p.client == nil {
			continue
		}
		online++
		if p.ViewPrivate {
			viewing = true
		}
	}
	return online, viewing
}

// SetPrivateViewer changes the live mirror flag for all online sessions of an
// account and returns how many presences were updated.
func (h *Hub) SetPrivateViewer(userID int64, on bool) int {
	if h == nil {
		return 0
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	count := 0
	for _, p := range h.presences {
		if !p.Auth || p.UserID == nil || *p.UserID != userID {
			continue
		}
		if p.client == nil {
			continue
		}
		p.ViewPrivate = on
		count++
	}
	return count
}

func (h *Hub) KickNick(nick, partReason, message, redirect string, reconnect bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	p := h.findPresenceByNickLocked(nick)
	if p == nil {
		return
	}
	h.removePresenceLocked(p, h.cfg.Get(), partReason, message, redirect, reconnect, true)
}

// PushTopic broadcasts the current topic of a room to its online members.
func (h *Hub) PushTopic(room string) {
	if h == nil || room == "" {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.broadcastTopicLocked(room, h.cfg.Get())
}

// KickUser disconnects all online presences belonging to a registered account.
func (h *Hub) KickUser(userID int64, partReason, message, redirect string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	cfg := h.cfg.Get()
	var targets []*Presence
	for _, p := range h.presences {
		if p.Auth && p.UserID != nil && *p.UserID == userID {
			targets = append(targets, p)
		}
	}
	for _, p := range targets {
		h.removePresenceLocked(p, cfg, partReason, message, redirect, false, true)
	}
}

func (h *Hub) DisconnectSession(sessionID, message, redirect string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	var targets []*Presence
	for _, p := range h.presences {
		if p.client != nil && p.SessionID == sessionID {
			targets = append(targets, p)
		}
	}
	cfg := h.cfg.Get()
	for _, p := range targets {
		h.removePresenceLocked(p, cfg, "вышел", message, redirect, false, true)
	}
}

func (h *Hub) KickByBan(ban store.Ban, message, redirect string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	cfg := h.cfg.Get()
	antiban := cfg.AccessLevel("antiban")
	var targets []*Presence
	for _, p := range h.presences {
		cand := moderation.BanCandidate{
			Nick: p.Nick, IP: p.IP, Host: p.Host,
			Access: p.Access, Authenticated: p.Auth,
		}
		if moderation.MatchesBan(&ban, cand) && p.effectiveAccess() < antiban {
			targets = append(targets, p)
		}
	}
	for _, p := range targets {
		h.removePresenceLocked(p, cfg, "BAN: "+ban.Reason, message, redirect, false, true)
	}
}

// RefreshUser reloads profile/settings/access of an online registered user.
func (h *Hub) RefreshUser(ctx context.Context, userID int64) {
	user, err := h.st.GetUserByID(ctx, userID)
	if err != nil {
		h.mu.Lock()
		defer h.mu.Unlock()
		cfg := h.cfg.Get()
		for _, p := range h.presences {
			if p.Auth && p.UserID != nil && *p.UserID == userID {
				h.removePresenceLocked(p, cfg, "Аккаунт удалён", "Аккаунт удалён.", "/", false, true)
			}
		}
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	cfg := h.cfg.Get()
	for _, p := range h.presences {
		if !p.Auth || p.UserID == nil || *p.UserID != userID {
			continue
		}
		if user.IsBanned {
			h.removePresenceLocked(p, cfg, "BAN: "+user.BanReason,
				"Вы отключены администратором: "+user.BanReason, "/", false, true)
			continue
		}
		access := user.Access
		if h.ownerNick != "" && strings.EqualFold(user.Nick, h.ownerNick) {
			access = 1000
		} else if user.AdminBlocked {
			access = 0
		}
		p.Access = access
		p.Good = user.Good
		p.Profile = domain.LoadProfile(user.ProfileJSON)
		p.Sex = p.Profile.Sex
		p.Settings = domain.LoadUserSettings(user.SettingsJSON, cfg)
		domain.SanitizeUserSettings(&p.Settings, 1000, cfg)
		p.Invisible = p.Settings.Invisible && access >= cfg.AccessLevel("invisible")
		p.Settings.Invisible = p.Invisible
		p.ViewPrivate = p.ViewPrivate && access >= cfg.AccessLevel("viewprivate")
		if p.Settings.StatusIndex < 0 || p.Settings.StatusIndex >= len(cfg.Statuses) {
			p.Settings.StatusIndex = 0
		}
		p.StatusIndex = p.Settings.StatusIndex
		p.MyStatus = p.Settings.MyStatus
		ign := map[string]bool{}
		if list, err := h.st.ListIgnores(ctx, userID); err == nil {
			for _, it := range list {
				ign[it.TargetNick] = true
			}
		}
		p.Ignore = ign
		if p.client != nil {
			if data, err := json.Marshal(map[string]any{"type": "self_update", "self": p.selfInfo(cfg)}); err == nil {
				p.client.enqueue(data)
			}
		}
		h.broadcastUsersLocked(p.Room, cfg)
	}
}

func (h *Hub) Shutdown(reason string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	data, _ := json.Marshal(map[string]any{"type": "shutdown", "message": reason})
	for _, p := range h.presences {
		if p.client != nil {
			c := p.client
			if c.enqueue(data) {
				time.AfterFunc(150*time.Millisecond, c.closeNow)
			}
		}
	}
}

func (h *Hub) broadcastTopicLocked(room string, cfg *settings.Settings) {
	var r *store.Room
	roomModel, err := h.st.GetRoom(context.Background(), room)
	if err == nil {
		r = roomModel
	}
	if r == nil {
		return
	}
	payload, _ := json.Marshal(map[string]any{
		"type": "topic", "room": r.Name, "topic_html": r.TopicHTML,
		"topic_text": r.TopicText, "topic_author": r.TopicAuthor,
		"topic_updated_at": r.TopicUpdatedAt,
	})
	for _, p := range h.presences {
		if p.Room == room && p.client != nil {
			p.client.enqueue(payload)
		}
	}
}

// RunMaintenance performs periodic cleanup and idle kicks.
func (h *Hub) RunMaintenance(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			h.maintenanceTick(ctx)
		}
	}
}

func (h *Hub) maintenanceTick(ctx context.Context) {
	now := time.Now()
	h.flushOnlineStats()
	cfg := h.cfg.Get()
	if n, err := h.st.DeleteExpiredBans(ctx, now.Unix()); err != nil {
		h.log.Warn("cleanup bans", "err", err)
	} else if n > 0 {
		h.log.Info("expired bans removed", "count", n)
	}
	if cfg.IgnoreTTLDays > 0 {
		before := now.Add(-time.Duration(cfg.IgnoreTTLDays) * 24 * time.Hour).Unix()
		if _, err := h.st.DeleteExpiredIgnores(ctx, before); err != nil {
			h.log.Warn("cleanup ignores", "err", err)
		}
	}
	if cfg.MessageRetentionDays > 0 {
		before := now.Add(-time.Duration(cfg.MessageRetentionDays) * 24 * time.Hour).Unix()
		if _, err := h.st.DeleteOldMessages(ctx, before); err != nil {
			h.log.Warn("cleanup messages", "err", err)
		}
	}
	if err := h.st.PruneJoinLog(ctx, cfg.JoinHistorySize, cfg.BanHistorySize); err != nil {
		h.log.Warn("prune join log", "err", err)
	}
	if _, err := h.st.CleanupSessions(ctx, now.Unix()); err != nil {
		h.log.Warn("cleanup sessions", "err", err)
	}
	if _, err := h.st.DeleteExpiredPasswordResets(ctx, now.Unix()); err != nil {
		h.log.Warn("cleanup password resets", "err", err)
	}

	if cfg.IdleKickMinutes > 0 {
		var nicks []string
		h.mu.Lock()
		noIdle := cfg.AccessLevel("noidlekick")
		limit := cfg.IdleKickMinutes * 60
		for _, p := range h.presences {
			if p.client == nil {
				continue
			}
			if p.effectiveAccess() >= noIdle {
				continue
			}
			if now.Unix()-p.LastSay.Unix() > int64(limit) {
				nicks = append(nicks, p.Nick)
			}
		}
		h.mu.Unlock()
		for _, nick := range nicks {
			h.KickNick(nick, "Кик за неактивность", "Вы отключены за неактивность.", "/", false)
		}
	}

	// Periodic topic reminders.
	if cfg.TopicTimeMinutes > 0 && time.Since(h.lastTopicPush) >= time.Duration(cfg.TopicTimeMinutes)*time.Minute {
		h.mu.Lock()
		rooms := h.listRoomInfosLocked()
		for _, r := range rooms {
			if r.TopicHTML != "" {
				h.broadcastTopicLocked(r.Name, cfg)
			}
		}
		h.lastTopicPush = now
		h.mu.Unlock()
	}
}
