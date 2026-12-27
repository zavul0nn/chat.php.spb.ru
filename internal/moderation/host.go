package moderation

import (
	"context"
	"net"
	"strings"
	"sync"
	"time"
)

type hostEntry struct {
	host    string
	expires time.Time
}

var hostCache = struct {
	sync.Mutex
	m map[string]hostEntry
}{m: map[string]hostEntry{}}

// ResolveHost does a short-timeout reverse DNS lookup with caching. It returns
// ip itself if the lookup fails. Joining a chat should not hang on broken DNS.
func ResolveHost(ip string) string {
	if ip == "" {
		return ""
	}
	if net.ParseIP(strings.TrimSpace(ip)) == nil {
		return ip
	}
	now := time.Now()
	hostCache.Lock()
	if e, ok := hostCache.m[ip]; ok && now.Before(e.expires) {
		hostCache.Unlock()
		return e.host
	}
	hostCache.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 350*time.Millisecond)
	defer cancel()
	host := ip
	ttl := 10 * time.Minute
	if names, err := net.DefaultResolver.LookupAddr(ctx, ip); err == nil && len(names) > 0 {
		host = strings.TrimSuffix(names[0], ".")
		ttl = time.Hour
	}
	hostCache.Lock()
	hostCache.m[ip] = hostEntry{host: host, expires: time.Now().Add(ttl)}
	hostCache.Unlock()
	return host
}
