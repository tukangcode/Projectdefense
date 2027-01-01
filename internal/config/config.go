package config

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type Config struct {
	AppName            string
	AppEnv             string
	AppURL             string
	HTTPAddr           string
	SessionSecret      string
	DBPath             string
	UploadDir          string
	LegacyUploadDir    string
	BootstrapAdminUser string
	BootstrapAdminPass string
	MapPollSeconds     int

	// BasePath is the URL prefix the app is mounted under, such as "/kcd" when a
	// reverse proxy serves it at example.com/kcd/. Empty means the root.
	BasePath string

	// TrustedProxies lists proxy IPs/CIDRs allowed to supply X-Forwarded-For /
	// X-Real-IP headers. Defaults to loopback (127.0.0.1/32, ::1/128).
	TrustedProxies []netip.Prefix

	// Telegram ingest. Secrets live here — never in the database, never in a
	// template, never in an audit row.
	TelegramBotToken      string
	TelegramWebhookSecret string
	// TelegramWebhookURL overrides the derived public webhook URL. Only needed
	// when APP_URL is not the host Telegram can reach.
	TelegramWebhookURL string
	// TelegramAPIBase overrides the Bot API host (self-hosted Bot API server,
	// or a local stub in tests).
	TelegramAPIBase string
	// TelegramBroadcastChat is an optional public channel (@username or -100...
	// chat ID) that receives approved report alerts and critical earthquake alerts.
	TelegramBroadcastChat string

	// Live external hazard feeds (BMKG/USGS earthquakes, Open-Meteo weather/AQI,
	// optional NASA FIRMS Karhutla hotspots).
	HazardsEnabled bool
	NASAFirmsKey   string
}

// TelegramWebhookPath is the fixed delivery path. The security control is the
// secret header, not the path, so the path stays predictable and testable.
const TelegramWebhookPath = "/telegram/webhook"

// WebhookURL is the public URL to register with Telegram.
func (c Config) WebhookURL() string {
	if c.TelegramWebhookURL != "" {
		return c.TelegramWebhookURL
	}
	return c.AppURL + TelegramWebhookPath
}

func Load() (Config, error) {
	cfg := Config{
		AppName:            getenv("APP_NAME", "Komodos"),
		AppEnv:             getenv("APP_ENV", "development"),
		AppURL:             strings.TrimRight(getenv("APP_URL", "http://localhost:8080"), "/"),
		HTTPAddr:           getenv("HTTP_ADDR", ":8080"),
		SessionSecret:      getenv("SESSION_SECRET", ""),
		DBPath:             getenv("DB_PATH", "data/komodos.db"),
		UploadDir:          getenv("UPLOAD_DIR", "data/uploads"),
		LegacyUploadDir:    strings.TrimSpace(os.Getenv("LEGACY_UPLOAD_DIR")),
		BootstrapAdminUser: getenv("BOOTSTRAP_ADMIN_USER", "admin"),
		BootstrapAdminPass: getenv("BOOTSTRAP_ADMIN_PASSWORD", "Admin123!"),
		MapPollSeconds:     getenvInt("MAP_POLL_SECONDS", 60),
		BasePath:           normalizeBasePath(os.Getenv("BASE_PATH")),
		TrustedProxies:     parseTrustedProxies(os.Getenv("TRUSTED_PROXIES")),

		TelegramBotToken:      strings.TrimSpace(os.Getenv("TELEGRAM_BOT_TOKEN")),
		TelegramWebhookSecret: strings.TrimSpace(os.Getenv("TELEGRAM_WEBHOOK_SECRET")),
		TelegramWebhookURL:    strings.TrimSpace(os.Getenv("TELEGRAM_WEBHOOK_URL")),
		TelegramAPIBase:       strings.TrimRight(strings.TrimSpace(os.Getenv("TELEGRAM_API_BASE")), "/"),
		TelegramBroadcastChat: strings.TrimSpace(os.Getenv("TELEGRAM_BROADCAST_CHAT")),
		HazardsEnabled:        getenvBool("HAZARDS_ENABLED", true),
		NASAFirmsKey:          strings.TrimSpace(os.Getenv("NASA_FIRMS_KEY")),
	}

	// Avoid silently creating a second database after upgrading without an .env.
	if strings.TrimSpace(os.Getenv("DB_PATH")) == "" {
		if _, err := os.Stat(cfg.DBPath); os.IsNotExist(err) {
			if files, _ := filepath.Glob("data/*.db"); len(files) > 0 {
				return cfg, fmt.Errorf("existing database found in data/: set DB_PATH to the database to use")
			}
		}
	}

	// Telegram is optional, but a half-configured bot is a security hole: with a
	// token and no secret the webhook would accept unauthenticated POSTs. Refuse
	// to start that way.
	if cfg.TelegramBotToken != "" && cfg.TelegramWebhookSecret == "" {
		return cfg, fmt.Errorf("TELEGRAM_WEBHOOK_SECRET must be set when TELEGRAM_BOT_TOKEN is configured")
	}
	if cfg.TelegramWebhookSecret != "" && len(cfg.TelegramWebhookSecret) < 16 {
		return cfg, fmt.Errorf("TELEGRAM_WEBHOOK_SECRET must be at least 16 characters")
	}
	if cfg.TelegramAPIBase != "" &&
		!strings.HasPrefix(cfg.TelegramAPIBase, "https://") &&
		!strings.HasPrefix(cfg.TelegramAPIBase, "http://") {
		return cfg, fmt.Errorf("TELEGRAM_API_BASE must be an http(s) URL")
	}

	if cfg.SessionSecret == "" || cfg.SessionSecret == "change-me-to-a-long-random-string" {
		if cfg.AppEnv == "production" {
			return cfg, fmt.Errorf("SESSION_SECRET must be set to a strong random value in production")
		}
		// Dev fallback — replace before any real deploy
		cfg.SessionSecret = "dev-only-insecure-session-secret-change-me"
	}

	if cfg.MapPollSeconds < 15 {
		cfg.MapPollSeconds = 15
	}

	return cfg, nil
}

func (c Config) IsDev() bool {
	return c.AppEnv != "production"
}

// IsTrustedProxy reports whether ip belongs to a configured reverse proxy.
func (c Config) IsTrustedProxy(ip string) bool {
	addr, err := netip.ParseAddr(strings.TrimSpace(ip))
	if err != nil {
		return false
	}
	addr = addr.Unmap()
	proxies := c.TrustedProxies
	if len(proxies) == 0 {
		return addr.IsLoopback()
	}
	for _, p := range proxies {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

// ClientIP returns the caller's IP address, trusting X-Forwarded-For / X-Real-IP
// only when the direct TCP peer is in TrustedProxies. This prevents clients from
// spoofing X-Forwarded-For to bypass IP rate limits or forge audit logs.
func (c Config) ClientIP(r *http.Request) string {
	peer := extractHost(r.RemoteAddr)
	if !c.IsTrustedProxy(peer) {
		return peer
	}
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		// Walk from right to left (closest hop first) and return the first
		// non-trusted IP; if all hops are trusted, fall back to the leftmost.
		for i := len(parts) - 1; i >= 0; i-- {
			cand := strings.TrimSpace(parts[i])
			if cand == "" {
				continue
			}
			if _, err := netip.ParseAddr(cand); err != nil {
				continue
			}
			if !c.IsTrustedProxy(cand) {
				return cand
			}
		}
		if first := strings.TrimSpace(parts[0]); first != "" {
			return first
		}
	}
	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		if _, err := netip.ParseAddr(xri); err == nil {
			return xri
		}
	}
	return peer
}

func extractHost(addr string) string {
	addr = strings.TrimSpace(addr)
	if host, _, err := net.SplitHostPort(addr); err == nil {
		return host
	}
	return strings.Trim(addr, "[]")
}

func parseTrustedProxies(raw string) []netip.Prefix {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return []netip.Prefix{
			netip.MustParsePrefix("127.0.0.1/32"),
			netip.MustParsePrefix("::1/128"),
		}
	}
	var out []netip.Prefix
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if p, err := netip.ParsePrefix(part); err == nil {
			out = append(out, p)
			continue
		}
		if a, err := netip.ParseAddr(part); err == nil {
			a = a.Unmap()
			bits := 128
			if a.Is4() {
				bits = 32
			}
			out = append(out, netip.PrefixFrom(a, bits))
		}
	}
	return out
}

// normalizeBasePath turns "/kcd/" into "/kcd" and rejects anything that is not
// a single clean path segment, so a bad value cannot escape the prefix.
func normalizeBasePath(v string) string {
	v = strings.TrimSpace(v)
	v = strings.TrimRight(v, "/")
	if v == "" || v == "/" {
		return ""
	}
	if !strings.HasPrefix(v, "/") || strings.Contains(v, "..") {
		return ""
	}
	return v
}

func getenv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func getenvInt(key string, fallback int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

func getenvBool(key string, fallback bool) bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	if v == "" {
		return fallback
	}
	switch v {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return fallback
	}
}
