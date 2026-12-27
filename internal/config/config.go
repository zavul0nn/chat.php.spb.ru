package config

import (
	"fmt"
	"net"
	"os"
	"strings"

	"github.com/BurntSushi/toml"
)

// Config is the bootstrap configuration of the server. Everything that can be
// changed by an administrator at runtime lives in the settings table instead.
type Config struct {
	// Listen is the TCP address the HTTP server binds to, e.g. 127.0.0.1:8080.
	Listen string `toml:"listen"`
	// Database is the path to the SQLite database file.
	Database string `toml:"database"`
	// PublicURL is the external URL users open the chat with. It is used for
	// cookie security, links in e-mails and Origin checks.
	PublicURL string `toml:"public_url"`
	// CookieName is the name of the session cookie.
	CookieName string `toml:"cookie_name"`
	// TrustedProxies is a list of CIDR ranges whose X-Forwarded-For /
	// X-Real-IP headers are trusted.
	TrustedProxies []string `toml:"trusted_proxies"`
	// OwnerNick is the nick of the chat owner (always access level 1000).
	OwnerNick string `toml:"owner_nick"`

	// Optional SMTP settings for password recovery e-mails.
	SMTPAddr     string `toml:"smtp_addr"`
	SMTPUser     string `toml:"smtp_user"`
	SMTPPassword string `toml:"smtp_password"`
	SMTPFrom     string `toml:"smtp_from"`
}

func Default() Config {
	return Config{
		Listen:         "127.0.0.1:8080",
		Database:       "data/chat.php.spb.db",
		PublicURL:      "http://127.0.0.1:8080",
		CookieName:     "chatphpspb_session",
		TrustedProxies: []string{},
	}
}

// Load reads a TOML config file. A missing file is not an error: defaults are
// returned instead, so the server can be started for the first time without
// any configuration.
func Load(path string) (Config, error) {
	cfg := Default()
	if path == "" {
		return cfg.normalize()
	}
	if _, err := os.Stat(path); err != nil {
		if os.IsNotExist(err) {
			return cfg.normalize()
		}
		return cfg, fmt.Errorf("stat config %q: %w", path, err)
	}
	if _, err := toml.DecodeFile(path, &cfg); err != nil {
		return cfg, fmt.Errorf("decode config %q: %w", path, err)
	}
	return cfg.normalize()
}

func (c Config) normalize() (Config, error) {
	c.Listen = strings.TrimSpace(c.Listen)
	if c.Listen == "" {
		c.Listen = "127.0.0.1:8080"
	}
	if _, _, err := net.SplitHostPort(c.Listen); err != nil {
		return c, fmt.Errorf("invalid listen address %q: %w", c.Listen, err)
	}
	if strings.TrimSpace(c.Database) == "" {
		c.Database = "data/chat.php.spb.db"
	}
	if strings.TrimSpace(c.PublicURL) == "" {
		c.PublicURL = "http://127.0.0.1:8080"
	}
	c.PublicURL = strings.TrimRight(strings.TrimSpace(c.PublicURL), "/")
	if strings.TrimSpace(c.CookieName) == "" {
		c.CookieName = "chatphpspb_session"
	}
	c.OwnerNick = strings.TrimSpace(c.OwnerNick)
	for i := range c.TrustedProxies {
		c.TrustedProxies[i] = strings.TrimSpace(c.TrustedProxies[i])
	}
	return c, nil
}

func (c Config) SecureCookies() bool {
	return strings.HasPrefix(c.PublicURL, "https://")
}
