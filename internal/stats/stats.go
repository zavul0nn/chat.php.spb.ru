// Package stats accumulates chat statistics in memory and periodically writes
// them to SQLite in batches. Counters and daily/monthly rows keep additive
// deltas; the online peak is a maximum.
package stats

import (
	"context"
	"errors"
	"log/slog"
	"sort"
	"sync"
	"time"

	"chat.php.spb/internal/settings"
	"chat.php.spb/internal/store"
)

const (
	dayLayout   = "2006-01-02"
	monthLayout = "2006-01"

	// defaultFlushInterval is close enough to real time for the admin UI while
	// keeping the number of SQLite transactions low.
	defaultFlushInterval = 10 * time.Second
	// finalFlushTimeout bounds the shutdown flush in Start.
	finalFlushTimeout = 5 * time.Second
)

// periodAgg holds additive statistics for one day or one month. PeakOnline is
// a maximum. The same struct is used for both stats_daily and stats_monthly.
type periodAgg struct {
	joins           int64
	registeredJoins int64
	messages        int64
	privateMessages int64
	bytes           int64
	onlineSeconds   int64
	peakOnline      int64
	bans            int64
	registrations   int64
}

func (p *periodAgg) add(o *periodAgg) {
	p.joins += o.joins
	p.registeredJoins += o.registeredJoins
	p.messages += o.messages
	p.privateMessages += o.privateMessages
	p.bytes += o.bytes
	p.onlineSeconds += o.onlineSeconds
	if o.peakOnline > p.peakOnline {
		p.peakOnline = o.peakOnline
	}
	p.bans += o.bans
	p.registrations += o.registrations
}

// userAgg holds additive per-user statistics for one day or one month.
type userAgg struct {
	joins           int64
	messages        int64
	privateMessages int64
	bytes           int64
	onlineSeconds   int64
}

func (u *userAgg) add(o *userAgg) {
	u.joins += o.joins
	u.messages += o.messages
	u.privateMessages += o.privateMessages
	u.bytes += o.bytes
	u.onlineSeconds += o.onlineSeconds
}

// countersAgg holds additive global counters plus the candidate peak.
type countersAgg struct {
	joins           int64
	registeredJoins int64
	messages        int64
	privateMessages int64
	bytes           int64
	onlineSeconds   int64
	bans            int64
	registrations   int64
	peakOnline      int64
	peakOnlineAt    time.Time
}

// userPeriodKey identifies one user's day or month row.
type userPeriodKey struct {
	userID int64
	period string
}

// accumulator is the in-memory delta since the previous flush.
type accumulator struct {
	counters   countersAgg
	days       map[string]*periodAgg
	months     map[string]*periodAgg
	userDays   map[userPeriodKey]*userAgg
	userMonths map[userPeriodKey]*userAgg
}

func newAccumulator() *accumulator {
	return &accumulator{
		days:       make(map[string]*periodAgg),
		months:     make(map[string]*periodAgg),
		userDays:   make(map[userPeriodKey]*userAgg),
		userMonths: make(map[userPeriodKey]*userAgg),
	}
}

func (a *accumulator) day(period string) *periodAgg {
	p := a.days[period]
	if p == nil {
		p = &periodAgg{}
		a.days[period] = p
	}
	return p
}

func (a *accumulator) month(period string) *periodAgg {
	p := a.months[period]
	if p == nil {
		p = &periodAgg{}
		a.months[period] = p
	}
	return p
}

func (a *accumulator) userDay(key userPeriodKey) *userAgg {
	u := a.userDays[key]
	if u == nil {
		u = &userAgg{}
		a.userDays[key] = u
	}
	return u
}

func (a *accumulator) userMonth(key userPeriodKey) *userAgg {
	u := a.userMonths[key]
	if u == nil {
		u = &userAgg{}
		a.userMonths[key] = u
	}
	return u
}

// merge adds another accumulator into a. It is used to restore a batch whose
// database write failed.
func (a *accumulator) merge(o *accumulator) {
	a.counters.joins += o.counters.joins
	a.counters.registeredJoins += o.counters.registeredJoins
	a.counters.messages += o.counters.messages
	a.counters.privateMessages += o.counters.privateMessages
	a.counters.bytes += o.counters.bytes
	a.counters.onlineSeconds += o.counters.onlineSeconds
	a.counters.bans += o.counters.bans
	a.counters.registrations += o.counters.registrations
	if o.counters.peakOnline > a.counters.peakOnline {
		a.counters.peakOnline = o.counters.peakOnline
		a.counters.peakOnlineAt = o.counters.peakOnlineAt
	} else if o.counters.peakOnline == a.counters.peakOnline &&
		a.counters.peakOnlineAt.IsZero() && !o.counters.peakOnlineAt.IsZero() {
		a.counters.peakOnlineAt = o.counters.peakOnlineAt
	}
	for period, src := range o.days {
		a.day(period).add(src)
	}
	for period, src := range o.months {
		a.month(period).add(src)
	}
	for key, src := range o.userDays {
		a.userDay(key).add(src)
	}
	for key, src := range o.userMonths {
		a.userMonth(key).add(src)
	}
}

// Manager records chat events in memory and flushes them to the store. It is
// safe for concurrent use. A zero Manager is not usable; construct it with New.
type Manager struct {
	st  *store.Store
	set *settings.Manager
	log *slog.Logger

	// interval is the background flush period. It is a field so tests can
	// shorten it; production code uses defaultFlushInterval.
	interval time.Duration

	mu  sync.Mutex
	acc *accumulator

	// flushMu serializes database writes and snapshots.
	flushMu sync.Mutex
}

// New creates a statistics manager. log may be nil, in which case the default
// logger is used.
func New(st *store.Store, set *settings.Manager, log *slog.Logger) *Manager {
	if log == nil {
		log = slog.Default()
	}
	return &Manager{
		st:       st,
		set:      set,
		log:      log,
		interval: defaultFlushInterval,
		acc:      newAccumulator(),
	}
}

func (m *Manager) currentSettings() *settings.Settings {
	if m == nil || m.set == nil {
		return nil
	}
	return m.set.Get()
}

func (m *Manager) warn(msg string, args ...any) {
	if m.log != nil {
		m.log.Warn(msg, args...)
	}
}

// Start runs the background flush loop until ctx is cancelled. It flushes once
// immediately and once more on shutdown. Call it in its own goroutine.
func (m *Manager) Start(ctx context.Context) {
	if m == nil {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	interval := m.interval
	if interval <= 0 {
		interval = defaultFlushInterval
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	// Also applies retention right away, even if nothing was recorded yet.
	_ = m.Flush(ctx)

	for {
		select {
		case <-ctx.Done():
			// Persist the last partial window. A cancelled request context
			// would make the flush fail, so use a fresh bounded one.
			fctx, cancel := context.WithTimeout(context.Background(), finalFlushTimeout)
			_ = m.Flush(fctx)
			cancel()
			return
		case <-ticker.C:
			_ = m.Flush(ctx)
		}
	}
}

// Flush writes the accumulated deltas and applies retention. On a database
// error the batch is put back into memory and the error is returned; Flush
// retries it on the next call. Errors are also logged.
func (m *Manager) Flush(ctx context.Context) error {
	if m == nil {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}

	m.flushMu.Lock()
	defer m.flushMu.Unlock()

	m.mu.Lock()
	acc := m.acc
	m.acc = newAccumulator()
	m.mu.Unlock()

	batch := buildBatch(acc)
	if !batchIsEmpty(batch) {
		if m.st == nil {
			err := errors.New("stats: store is nil")
			m.restore(acc)
			m.warn("flush stats", "err", err)
			return err
		}
		if err := m.st.ApplyStats(ctx, batch); err != nil {
			m.restore(acc)
			m.warn("flush stats", "err", err)
			return err
		}
	}
	if err := m.prune(ctx); err != nil {
		m.warn("prune stats", "err", err)
		return err
	}
	return nil
}

func (m *Manager) restore(acc *accumulator) {
	if acc == nil {
		return
	}
	m.mu.Lock()
	m.acc.merge(acc)
	m.mu.Unlock()
}

// Reset discards everything accumulated in memory and clears all stored
// statistics, counters and per-user rows (the admin "delstat" action). Events
// recorded while Reset runs go into a fresh accumulator and are flushed
// normally later. Reset does not touch the join history.
func (m *Manager) Reset(ctx context.Context) error {
	if m == nil {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}

	m.flushMu.Lock()
	defer m.flushMu.Unlock()

	m.mu.Lock()
	m.acc = newAccumulator()
	m.mu.Unlock()

	if m.st == nil {
		return errors.New("stats: store is nil")
	}
	if err := m.st.ClearStats(ctx); err != nil {
		m.warn("reset stats", "err", err)
		return err
	}
	return nil
}

// prune enforces the retention settings. A day/month limit of 0 disables
// pruning for that table. JoinHistorySize and BanHistorySize are passed
// straight to Store.PruneJoinLog, where 0 means "keep no rows".
func (m *Manager) prune(ctx context.Context) error {
	if m.st == nil {
		return nil
	}
	cfg := m.currentSettings()
	if cfg == nil {
		return nil
	}
	minDay, minMonth, minUserDay, minUserMonth := retentionBoundaries(time.Now(), cfg)
	if err := m.st.PruneStats(ctx, minDay, minMonth, minUserDay, minUserMonth); err != nil {
		return err
	}
	if err := m.st.PruneJoinLog(ctx, cfg.JoinHistorySize, cfg.BanHistorySize); err != nil {
		return err
	}
	return nil
}

// retentionBoundaries returns the first day/month to keep for each table. An
// empty string means "do not prune that table". A limit of N keeps the current
// period and the previous N-1 periods.
func retentionBoundaries(now time.Time, cfg *settings.Settings) (minDay, minMonth, minUserDay, minUserMonth string) {
	now = now.In(time.Local)
	years, months, _ := now.Date()
	monthStart := time.Date(years, months, 1, 0, 0, 0, 0, now.Location())
	if cfg.StatDays > 0 {
		minDay = now.AddDate(0, 0, -(cfg.StatDays - 1)).Format(dayLayout)
	}
	if cfg.StatMonths > 0 {
		minMonth = monthStart.AddDate(0, -(cfg.StatMonths - 1), 0).Format(monthLayout)
	}
	if cfg.UserStatDays > 0 {
		minUserDay = now.AddDate(0, 0, -(cfg.UserStatDays - 1)).Format(dayLayout)
	}
	if cfg.UserStatMonths > 0 {
		minUserMonth = monthStart.AddDate(0, -(cfg.UserStatMonths - 1), 0).Format(monthLayout)
	}
	return minDay, minMonth, minUserDay, minUserMonth
}

// buildBatch converts an accumulator into the store batch. Period keys are
// sorted to keep writes deterministic.
func buildBatch(a *accumulator) store.StatsBatch {
	b := store.StatsBatch{
		Counters: store.StatsCountersDelta{
			Joins:           a.counters.joins,
			RegisteredJoins: a.counters.registeredJoins,
			Messages:        a.counters.messages,
			PrivateMessages: a.counters.privateMessages,
			Bytes:           a.counters.bytes,
			OnlineSeconds:   a.counters.onlineSeconds,
			Bans:            a.counters.bans,
			Registrations:   a.counters.registrations,
			PeakOnline:      a.counters.peakOnline,
		},
	}
	if !a.counters.peakOnlineAt.IsZero() {
		b.Counters.PeakOnlineAt = a.counters.peakOnlineAt.Unix()
	}

	dayKeys := make([]string, 0, len(a.days))
	for period := range a.days {
		dayKeys = append(dayKeys, period)
	}
	sort.Strings(dayKeys)
	for _, period := range dayKeys {
		b.Daily = append(b.Daily, statsDelta(period, a.days[period]))
	}

	monthKeys := make([]string, 0, len(a.months))
	for period := range a.months {
		monthKeys = append(monthKeys, period)
	}
	sort.Strings(monthKeys)
	for _, period := range monthKeys {
		b.Monthly = append(b.Monthly, statsDelta(period, a.months[period]))
	}

	for _, key := range sortedUserKeys(a.userDays) {
		b.UserDaily = append(b.UserDaily, userStatsDelta(key, a.userDays[key]))
	}
	for _, key := range sortedUserKeys(a.userMonths) {
		b.UserMonthly = append(b.UserMonthly, userStatsDelta(key, a.userMonths[key]))
	}
	return b
}

func statsDelta(period string, p *periodAgg) store.StatsDelta {
	return store.StatsDelta{
		Period:          period,
		Joins:           p.joins,
		RegisteredJoins: p.registeredJoins,
		Messages:        p.messages,
		PrivateMessages: p.privateMessages,
		Bytes:           p.bytes,
		OnlineSeconds:   p.onlineSeconds,
		PeakOnline:      p.peakOnline,
		Bans:            p.bans,
		Registrations:   p.registrations,
	}
}

func userStatsDelta(key userPeriodKey, u *userAgg) store.UserStatsDelta {
	return store.UserStatsDelta{
		UserID:          key.userID,
		Period:          key.period,
		Joins:           u.joins,
		Messages:        u.messages,
		PrivateMessages: u.privateMessages,
		Bytes:           u.bytes,
		OnlineSeconds:   u.onlineSeconds,
	}
}

func sortedUserKeys(m map[userPeriodKey]*userAgg) []userPeriodKey {
	keys := make([]userPeriodKey, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].userID != keys[j].userID {
			return keys[i].userID < keys[j].userID
		}
		return keys[i].period < keys[j].period
	})
	return keys
}

func batchIsEmpty(b store.StatsBatch) bool {
	if len(b.Daily) > 0 || len(b.Monthly) > 0 ||
		len(b.UserDaily) > 0 || len(b.UserMonthly) > 0 {
		return false
	}
	c := b.Counters
	return c.Joins == 0 && c.RegisteredJoins == 0 && c.Messages == 0 &&
		c.PrivateMessages == 0 && c.Bytes == 0 && c.OnlineSeconds == 0 &&
		c.Bans == 0 && c.Registrations == 0 && c.PeakOnline == 0 &&
		c.PeakOnlineAt == 0
}

// normalizeTime substitutes the current time for a zero time.
func normalizeTime(t time.Time) time.Time {
	if t.IsZero() {
		return time.Now()
	}
	return t
}

// periodKeys returns the local day and month keys for t.
func periodKeys(t time.Time) (day, month string) {
	lt := t.Local()
	return lt.Format(dayLayout), lt.Format(monthLayout)
}

// RecordJoin records a successful join. registered marks a registered user;
// userID is used for personal statistics only.
func (m *Manager) RecordJoin(t time.Time, registered bool, userID *int64) {
	if m == nil {
		return
	}
	cfg := m.currentSettings()
	if cfg == nil || !cfg.StatEnabled {
		return
	}
	var uid int64
	personal := cfg.StatPersonal && registered && userID != nil && *userID > 0
	if personal {
		uid = *userID
	}
	t = normalizeTime(t)
	day, month := periodKeys(t)

	m.mu.Lock()
	defer m.mu.Unlock()

	m.acc.counters.joins++
	if registered {
		m.acc.counters.registeredJoins++
	}
	if cfg.StatDynamics {
		d := m.acc.day(day)
		d.joins++
		if registered {
			d.registeredJoins++
		}
		mo := m.acc.month(month)
		mo.joins++
		if registered {
			mo.registeredJoins++
		}
	}
	if personal {
		m.acc.userDay(userPeriodKey{uid, day}).joins++
		m.acc.userMonth(userPeriodKey{uid, month}).joins++
	}
}

// RecordMessage records one message. private selects private_messages instead
// of messages; bytes is the message text size and is counted for both kinds.
// Personal statistics require registered == true and a positive userID.
func (m *Manager) RecordMessage(t time.Time, private bool, sizeBytes int, userID *int64, registered bool) {
	if m == nil {
		return
	}
	cfg := m.currentSettings()
	if cfg == nil || !cfg.StatEnabled {
		return
	}
	if sizeBytes < 0 {
		sizeBytes = 0
	}
	bytes := int64(sizeBytes)
	var uid int64
	personal := cfg.StatPersonal && registered && userID != nil && *userID > 0
	if personal {
		uid = *userID
	}
	t = normalizeTime(t)
	day, month := periodKeys(t)

	m.mu.Lock()
	defer m.mu.Unlock()

	if private {
		m.acc.counters.privateMessages++
	} else {
		m.acc.counters.messages++
	}
	m.acc.counters.bytes += bytes
	if cfg.StatDynamics {
		d := m.acc.day(day)
		if private {
			d.privateMessages++
		} else {
			d.messages++
		}
		d.bytes += bytes
		mo := m.acc.month(month)
		if private {
			mo.privateMessages++
		} else {
			mo.messages++
		}
		mo.bytes += bytes
	}
	if personal {
		ud := m.acc.userDay(userPeriodKey{uid, day})
		if private {
			ud.privateMessages++
		} else {
			ud.messages++
		}
		ud.bytes += bytes
		um := m.acc.userMonth(userPeriodKey{uid, month})
		if private {
			um.privateMessages++
		} else {
			um.messages++
		}
		um.bytes += bytes
	}
}

// RecordBan records one ban (manual or automatic).
func (m *Manager) RecordBan(t time.Time) {
	if m == nil {
		return
	}
	cfg := m.currentSettings()
	if cfg == nil || !cfg.StatEnabled {
		return
	}
	t = normalizeTime(t)
	day, month := periodKeys(t)

	m.mu.Lock()
	defer m.mu.Unlock()

	m.acc.counters.bans++
	if cfg.StatDynamics {
		m.acc.day(day).bans++
		m.acc.month(month).bans++
	}
}

// RecordRegistration records one new registration.
func (m *Manager) RecordRegistration(t time.Time) {
	if m == nil {
		return
	}
	cfg := m.currentSettings()
	if cfg == nil || !cfg.StatEnabled {
		return
	}
	t = normalizeTime(t)
	day, month := periodKeys(t)

	m.mu.Lock()
	defer m.mu.Unlock()

	m.acc.counters.registrations++
	if cfg.StatDynamics {
		m.acc.day(day).registrations++
		m.acc.month(month).registrations++
	}
}

// AddOnlineSeconds adds time spent online by one user. Non-positive values are
// ignored. Global online_seconds includes guests; personal rows only for
// registered users with a positive userID.
func (m *Manager) AddOnlineSeconds(t time.Time, userID *int64, registered bool, seconds int64) {
	if m == nil || seconds <= 0 {
		return
	}
	cfg := m.currentSettings()
	if cfg == nil || !cfg.StatEnabled {
		return
	}
	var uid int64
	personal := cfg.StatPersonal && registered && userID != nil && *userID > 0
	if personal {
		uid = *userID
	}
	t = normalizeTime(t)
	day, month := periodKeys(t)

	m.mu.Lock()
	defer m.mu.Unlock()

	m.acc.counters.onlineSeconds += seconds
	if cfg.StatDynamics {
		m.acc.day(day).onlineSeconds += seconds
		m.acc.month(month).onlineSeconds += seconds
	}
	if personal {
		m.acc.userDay(userPeriodKey{uid, day}).onlineSeconds += seconds
		m.acc.userMonth(userPeriodKey{uid, month}).onlineSeconds += seconds
	}
}

// SetPeakOnline reports the current number of online users. Only a peak higher
// than the one already seen in the current window (and, at flush, in the
// database) changes the stored peak; non-positive values are ignored.
func (m *Manager) SetPeakOnline(t time.Time, n int) {
	if m == nil || n <= 0 {
		return
	}
	cfg := m.currentSettings()
	if cfg == nil || !cfg.StatEnabled {
		return
	}
	t = normalizeTime(t)
	day, month := periodKeys(t)
	peak := int64(n)

	m.mu.Lock()
	defer m.mu.Unlock()

	if peak > m.acc.counters.peakOnline {
		m.acc.counters.peakOnline = peak
		m.acc.counters.peakOnlineAt = t
	}
	if cfg.StatDynamics {
		if d := m.acc.day(day); peak > d.peakOnline {
			d.peakOnline = peak
		}
		if mo := m.acc.month(month); peak > mo.peakOnline {
			mo.peakOnline = peak
		}
	}
}
