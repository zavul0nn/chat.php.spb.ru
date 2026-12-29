package server

import (
	"bufio"
	"errors"
	"html/template"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"chat.php.spb/internal/chat"
	"chat.php.spb/internal/config"
	"chat.php.spb/internal/settings"
	"chat.php.spb/internal/stats"
	"chat.php.spb/internal/store"
	webui "chat.php.spb/web"
)

// Server holds the long-lived dependencies of the HTTP application.
type Server struct {
	cfg config.Config
	st  *store.Store
	log *slog.Logger
	set *settings.Manager
	hub *chat.Hub

	trustedNets []*net.IPNet
	tmpl        map[string]*template.Template
	ownerNick   string
	startedAt   time.Time
	limiter     *attemptLimiter
	stats       *stats.Manager
}

// SetStats attaches the statistics manager used by server handlers.
func (s *Server) SetStats(m *stats.Manager) { s.stats = m }

func New(cfg config.Config, st *store.Store, set *settings.Manager, hub *chat.Hub, log *slog.Logger) (*Server, error) {
	s := &Server{
		cfg: cfg, st: st, log: log, set: set, hub: hub,
		ownerNick: strings.TrimSpace(cfg.OwnerNick),
		startedAt: time.Now(), limiter: newAttemptLimiter(),
	}
	for _, cidr := range cfg.TrustedProxies {
		_, ipnet, err := net.ParseCIDR(cidr)
		if err != nil {
			log.Warn("ignoring invalid trusted proxy CIDR", "cidr", cidr, "err", err)
			continue
		}
		s.trustedNets = append(s.trustedNets, ipnet)
	}
	hub.SetOwnerNick(s.ownerNick)
	tmpls, err := loadTemplates()
	if err != nil {
		return nil, err
	}
	s.tmpl = tmpls
	return s, nil
}

func (s *Server) Handler() http.Handler {
	root := http.NewServeMux()
	root.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok\n"))
	})
	// Legacy public text API for bots and widgets.
	root.HandleFunc("GET /pub.php", s.handleLegacyPub)

	staticFS, err := fs.Sub(webui.FS, "static")
	if err == nil {
		root.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.FS(staticFS))))
	} else {
		s.log.Warn("static assets unavailable", "err", err)
	}

	app := http.NewServeMux()
	s.registerRoutes(app)
	protected := s.withCSRF(app)
	protected = s.withUser(protected)
	protected = s.withSession(protected)
	root.Handle("/", protected)

	return s.withRecover(s.withSecurityHeaders(s.withAccessLog(root)))
}

func (s *Server) registerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /{$}", s.handleIndex)
	mux.HandleFunc("POST /login", s.handleLogin)
	mux.HandleFunc("POST /theme", s.handleTheme)
	mux.HandleFunc("GET /register", s.handleRegisterGet)
	mux.HandleFunc("POST /register", s.handleRegisterPost)
	mux.HandleFunc("POST /enter", s.handleGuestEnter)
	mux.HandleFunc("POST /logout", s.handleLogout)
	mux.HandleFunc("GET /forgot", s.handleForgotGet)
	mux.HandleFunc("POST /forgot", s.handleForgotPost)
	mux.HandleFunc("GET /reset", s.handleResetGet)
	mux.HandleFunc("POST /reset", s.handleResetPost)
	mux.HandleFunc("GET /chat", s.handleChat)
	mux.HandleFunc("GET /ws", s.handleWS)
	mux.HandleFunc("GET /profile", s.handleProfileGet)
	mux.HandleFunc("POST /profile", s.handleProfilePost)
	mux.HandleFunc("POST /profile/settings", s.handleProfileSettingsPost)
	mux.HandleFunc("POST /profile/events", s.handleProfileEventsPost)
	mux.HandleFunc("POST /profile/password", s.handleProfilePasswordPost)
	mux.HandleFunc("POST /profile/delete", s.handleProfileDeletePost)
	mux.HandleFunc("POST /profile/ignore/remove", s.handleProfileIgnoreRemove)
	mux.HandleFunc("GET /help", s.handleHelp)
	mux.HandleFunc("GET /people", s.handlePeople)
	mux.HandleFunc("GET /user", s.handlePublicProfile)
	mux.HandleFunc("GET /photos", s.handlePhotos)
	mux.HandleFunc("POST /photos/upload", s.handlePhotoUpload)
	mux.HandleFunc("GET /photo", s.handlePhoto)
	mux.HandleFunc("POST /photo/vote", s.handlePhotoVote)
	mux.HandleFunc("POST /photo/comment", s.handlePhotoComment)
	mux.HandleFunc("POST /photo/delete", s.handlePhotoDelete)
	mux.HandleFunc("POST /photo/comment/delete", s.handlePhotoCommentDelete)
	mux.HandleFunc("GET /media/photo/{id}", s.handlePhotoMedia)
	mux.HandleFunc("GET /graphic-nick", s.handleGraphicNick)
	mux.HandleFunc("POST /graphic-nick", s.handleGraphicNickPost)
	mux.HandleFunc("GET /media/nick/{id}", s.handleGraphicNickMedia)
	mux.HandleFunc("GET /my-messages", s.handleMyMessages)
	mux.HandleFunc("GET /ratings", s.handleRatings)
	mux.HandleFunc("GET /my-stats", s.handleMyStats)
	mux.HandleFunc("GET /news", s.handleNews)
	mux.HandleFunc("GET /commands", s.handleCommands)
	mux.HandleFunc("GET /rules", s.handleRules)
	mux.HandleFunc("GET /banlist", s.handleBanlist)
	mux.HandleFunc("GET /zags", s.handleZags)
	mux.HandleFunc("POST /zags/propose", s.handleZagsPropose)
	mux.HandleFunc("POST /zags/accept", s.handleZagsAccept)
	mux.HandleFunc("POST /zags/decline", s.handleZagsDecline)
	mux.HandleFunc("POST /zags/cancel", s.handleZagsCancel)
	mux.HandleFunc("POST /zags/divorce", s.handleZagsDivorce)
	mux.HandleFunc("GET /zags/certificate", s.handleMarriageCertificate)
	mux.HandleFunc("GET /admin/news", s.handleAdminNewsGet)
	mux.HandleFunc("POST /admin/news", s.handleAdminNewsPost)
	mux.HandleFunc("GET /admin/rules", s.handleAdminRulesGet)
	mux.HandleFunc("POST /admin/rules", s.handleAdminRulesPost)
	mux.HandleFunc("GET /admin/zags", s.handleAdminZagsGet)
	mux.HandleFunc("POST /admin/zags/delete", s.handleAdminZagsDelete)
	mux.HandleFunc("GET /admin/private", s.handleAdminPrivateGet)
	mux.HandleFunc("POST /admin/private/toggle", s.handleAdminPrivateToggle)
	mux.HandleFunc("GET /my-smiles", s.handleMySmilesGet)
	mux.HandleFunc("POST /my-smiles", s.handleMySmilesPost)
	mux.HandleFunc("GET /api/public/online", s.handlePublicOnline)
	mux.HandleFunc("GET /api/public/last", s.handlePublicLast)
	mux.HandleFunc("GET /api/public/talklog", s.handlePublicTalklog)
	mux.HandleFunc("GET /music/track/{id}/audio", s.handleMusicAudio)
	mux.HandleFunc("GET /api/music/library", s.handleMusicLibrary)
	mux.HandleFunc("POST /api/music/tracks/{id}/request", s.handleMusicTrackRequest)
	mux.HandleFunc("POST /api/music/tracks/{id}/play", s.handleMusicPlayTrack)
	mux.HandleFunc("POST /api/music/tracks/{id}/update", s.handleMusicTrackUpdate)
	mux.HandleFunc("POST /api/music/tracks/{id}/delete", s.handleMusicTrackDelete)
	mux.HandleFunc("POST /api/music/requests/{id}/play", s.handleMusicPlayRequest)
	mux.HandleFunc("POST /api/music/requests/{id}/reject", s.handleMusicRejectRequest)
	mux.HandleFunc("POST /api/music/suggestions/{id}/fulfill", s.handleMusicFulfillSuggestion)
	mux.HandleFunc("POST /api/music/suggestions/{id}/reject", s.handleMusicRejectSuggestion)
	mux.HandleFunc("POST /api/music/suggest", s.handleMusicSuggest)
	mux.HandleFunc("POST /api/music/upload", s.handleMusicUpload)
	mux.HandleFunc("POST /api/music/sections", s.handleMusicSectionCreate)
	mux.HandleFunc("POST /api/music/sections/{id}", s.handleMusicSectionRename)
	mux.HandleFunc("POST /api/music/sections/{id}/delete", s.handleMusicSectionDelete)

	s.registerAdminRoutes(mux)
}

func (s *Server) withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		h.Set("Content-Security-Policy",
			"default-src 'self'; img-src 'self' data: https:; style-src 'self' 'unsafe-inline'; "+
				"script-src 'self'; connect-src 'self' ws: wss:; frame-ancestors 'none'; base-uri 'self'; form-action 'self'")
		next.ServeHTTP(w, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	n, err := r.ResponseWriter.Write(b)
	r.bytes += n
	return n, err
}

// Unwrap lets http.ResponseController find the underlying ResponseWriter
// (including http.Hijacker, which WebSocket upgrades require).
func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

func (r *statusRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	h, ok := r.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, errors.New("hijacking not supported")
	}
	r.status = http.StatusSwitchingProtocols
	return h.Hijack()
}

func (r *statusRecorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (s *Server) withAccessLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/static/") || r.URL.Path == "/healthz" {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w}
		next.ServeHTTP(rec, r)
		status := rec.status
		if status == 0 {
			status = http.StatusOK
		}
		s.log.Info("http",
			"method", r.Method, "path", r.URL.Path, "status", status,
			"bytes", rec.bytes, "dur_ms", time.Since(start).Milliseconds(),
			"ip", s.clientIP(r))
	})
}

func (s *Server) withRecover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				s.log.Error("panic serving request", "panic", v, "path", r.URL.Path)
				http.Error(w, "internal server error", http.StatusInternalServerError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (s *Server) clientIP(r *http.Request) string {
	remote, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		remote = r.RemoteAddr
	}
	ip := net.ParseIP(remote)
	if ip == nil || !s.isTrustedProxy(ip) {
		return remote
	}
	if real := strings.TrimSpace(r.Header.Get("X-Real-IP")); real != "" {
		if v := net.ParseIP(real); v != nil {
			return v.String()
		}
	}
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		first := strings.TrimSpace(strings.Split(xff, ",")[0])
		if v := net.ParseIP(first); v != nil {
			return v.String()
		}
	}
	return remote
}

func (s *Server) isTrustedProxy(ip net.IP) bool {
	for _, n := range s.trustedNets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

// attemptLimiter is a small in-memory failed-attempt tracker for logins.
type attemptLimiter struct {
	mu sync.Mutex
	m  map[string]*attemptState
}

type attemptState struct {
	times        []time.Time
	blockedUntil time.Time
}

func newAttemptLimiter() *attemptLimiter {
	return &attemptLimiter{m: map[string]*attemptState{}}
}

func (l *attemptLimiter) allowed(key string, max int, window time.Duration) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	st := l.m[key]
	if st == nil {
		return true, 0
	}
	if now.Before(st.blockedUntil) {
		return false, time.Until(st.blockedUntil)
	}
	cutoff := now.Add(-window)
	keep := st.times[:0]
	for _, t := range st.times {
		if t.After(cutoff) {
			keep = append(keep, t)
		}
	}
	st.times = keep
	if len(st.times) >= max {
		return false, 0
	}
	return true, 0
}

func (l *attemptLimiter) failed(key string, max int, window, block time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	st := l.m[key]
	if st == nil {
		st = &attemptState{}
		l.m[key] = st
	}
	st.times = append(st.times, now)
	if len(st.times) >= max {
		st.blockedUntil = now.Add(block)
		st.times = nil
	}
	if len(l.m) > 10000 {
		for k, v := range l.m {
			if len(v.times) == 0 && now.After(v.blockedUntil) {
				delete(l.m, k)
			}
		}
	}
}

func (l *attemptLimiter) reset(key string) {
	l.mu.Lock()
	delete(l.m, key)
	l.mu.Unlock()
}

// context keys
type contextKey int

const (
	sessionContextKey contextKey = iota
	userContextKey
)

func currentUser(r *http.Request) *store.User {
	u, _ := r.Context().Value(userContextKey).(*store.User)
	return u
}

var errUserGone = errors.New("user gone")
