package server

import (
	"context"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"chat.php.spb/internal/store"
)

// adminPageSize is the number of rows on paginated admin screens.
const adminPageSize = 50

// adminPageLink is one entry of the pagination bar.
type adminPageLink struct {
	Num     int
	URL     string
	Current bool
	Gap     bool
}

// adminPager is the data passed to the "admin_pager" template.
type adminPager struct {
	Page    int
	Pages   int
	Total   int
	PrevURL string
	NextURL string
	Links   []adminPageLink
}

func adminPageCount(total, pageSize int) int {
	if pageSize <= 0 {
		pageSize = 1
	}
	if total <= 0 {
		return 1
	}
	return (total + pageSize - 1) / pageSize
}

func parseAdminPage(r *http.Request) int {
	raw := strings.TrimSpace(r.URL.Query().Get("page"))
	if raw == "" {
		return 1
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 {
		return 1
	}
	// Prevent absurd offsets and integer overflow in (page-1)*pageSize.
	if n > 100000 {
		n = 100000
	}
	return n
}

func adminPageURL(basePath, query string, page int) string {
	values := url.Values{}
	if query != "" {
		values.Set("q", query)
	}
	if page > 1 {
		values.Set("page", strconv.Itoa(page))
	}
	if encoded := values.Encode(); encoded != "" {
		return basePath + "?" + encoded
	}
	return basePath
}

func newAdminPager(basePath, query string, page, pageSize, total int) adminPager {
	pages := adminPageCount(total, pageSize)
	if page < 1 {
		page = 1
	}
	if page > pages {
		page = pages
	}
	pager := adminPager{Page: page, Pages: pages, Total: total}
	if pages <= 1 {
		return pager
	}
	if page > 1 {
		pager.PrevURL = adminPageURL(basePath, query, page-1)
	}
	if page < pages {
		pager.NextURL = adminPageURL(basePath, query, page+1)
	}
	seen := map[int]bool{}
	var nums []int
	add := func(n int) {
		if n < 1 || n > pages || seen[n] {
			return
		}
		seen[n] = true
		nums = append(nums, n)
	}
	add(1)
	for n := page - 2; n <= page+2; n++ {
		add(n)
	}
	add(pages)
	sort.Ints(nums)
	prev := 0
	for _, n := range nums {
		if prev != 0 && n > prev+1 {
			pager.Links = append(pager.Links, adminPageLink{Gap: true})
		}
		pager.Links = append(pager.Links, adminPageLink{
			Num: n, URL: adminPageURL(basePath, query, n), Current: n == page,
		})
		prev = n
	}
	return pager
}

// parsePathID reads a positive numeric path value.
func parsePathID(r *http.Request, name string) (int64, bool) {
	raw := strings.TrimSpace(r.PathValue(name))
	if raw == "" {
		return 0, false
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

func clipRunes(s string, max int) string {
	if max <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max])
}

func (s *Server) requireAnyRight(w http.ResponseWriter, r *http.Request, rights ...string) (*store.User, int, bool) {
	user, ok := s.requireAuth(w, r)
	if !ok {
		return nil, 0, false
	}
	cfg := s.set.Get()
	access := s.userAccess(user)
	for _, right := range rights {
		if access >= cfg.AccessLevel(right) {
			return user, access, true
		}
	}
	s.renderMessage(w, r, http.StatusForbidden, "Доступ запрещён", "Недостаточно прав для этого раздела.")
	return nil, 0, false
}

// requireRightOrOwner is used for administrator management, where the owner
// is explicitly allowed to act even if the admin_list threshold is raised.
func (s *Server) requireRightOrOwner(w http.ResponseWriter, r *http.Request, right string) (*store.User, int, bool) {
	user, ok := s.requireAuth(w, r)
	if !ok {
		return nil, 0, false
	}
	access := s.userAccess(user)
	if s.isOwner(user) {
		return user, access, true
	}
	if access < s.set.Get().AccessLevel(right) {
		s.renderMessage(w, r, http.StatusForbidden, "Доступ запрещён", "Недостаточно прав для этого раздела.")
		return nil, 0, false
	}
	return user, access, true
}

func (s *Server) requireOwner(w http.ResponseWriter, r *http.Request) (*store.User, int, bool) {
	user, ok := s.requireAuth(w, r)
	if !ok {
		return nil, 0, false
	}
	if !s.isOwner(user) {
		s.renderMessage(w, r, http.StatusForbidden, "Доступ запрещён", "Этот раздел доступен только владельцу чата.")
		return nil, 0, false
	}
	return user, s.userAccess(user), true
}

// adminTargetLevel returns the level against which management permissions are
// checked. It uses the stored access level so that a blocked administrator is
// still protected from a lower-level admin. The owner is always level 1000.
func (s *Server) adminTargetLevel(u *store.User) int {
	if u == nil {
		return 0
	}
	if s.isOwner(u) {
		return 1000
	}
	return u.Access
}

// canManageUser reports whether actor may edit/delete the target and whether
// the target is protected. The owner is protected even from themselves; the
// owner may manage everyone else, while other admins only manage strictly
// lower targets.
func (s *Server) canManageUser(actor *store.User, actorAccess int, target *store.User) bool {
	if actor == nil || target == nil {
		return false
	}
	if s.isOwner(target) {
		return false
	}
	if s.isOwner(actor) {
		return true
	}
	return actorAccess > s.adminTargetLevel(target)
}

// adminLogAction writes an entry to admin_log. Logging failures must not abort
// the administrative action itself.
func (s *Server) adminLogAction(ctx context.Context, actor *store.User, action, target, details, ip string) {
	if actor == nil {
		return
	}
	entry := &store.AdminLogEntry{
		AdminID:   &actor.ID,
		AdminNick: actor.Nick,
		Action:    action,
		Target:    clipRunes(target, 500),
		Details:   clipRunes(details, 2000),
		IP:        ip,
	}
	if err := s.st.InsertAdminLog(ctx, entry); err != nil {
		s.log.Warn("insert admin log", "action", action, "err", err)
	}
}
