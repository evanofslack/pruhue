// Package config reads the server's settings from the environment.
package config

import (
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config is everything the server reads from the environment. A value that
// doesn't parse is logged and the default kept.
type Config struct {
	Port         string // PORT
	StaticDir    string // STATIC_DIR: the web app's static export
	DatabasePath string // DATABASE_PATH: the sqlite file
	MetricsAddr  string // METRICS_ADDR: where /metrics is served, empty for off; never the public port
	BaseURL      string // BASE_URL: the public origin, e.g. https://pruhue.com
	TrustProxy   bool   // TRUST_PROXY: take the client address from CF-Connecting-IP / X-Forwarded-For
	Dev          bool   // DEV: dev-only routes and relaxed origins
	// DevNow (DEV_NOW, RFC3339, only with DEV) starts the server's clock at a
	// set time, so e2e can play a December night in any month.
	DevNow  time.Time
	Version string // set by main, not the environment

	PublicRateLimit int // PUBLIC_RATE_LIMIT: public api requests per minute per client
	AuthRateLimit   int // AUTH_RATE_LIMIT: sign-in attempts (and claim code lookups) per minute per client
	WriteRateLimit  int // WRITE_RATE_LIMIT: changes (sightings, reactions, replies, …) per minute per person

	ScrapeEnabled  bool          // SCRAPE_ENABLED
	ScrapeInterval time.Duration // SCRAPE_INTERVAL

	RPID      string   // RP_ID: the WebAuthn relying party id, the host of BASE_URL by default
	RPOrigins []string // RP_ORIGINS: comma separated origins allowed to use passkeys, BASE_URL by default

	SignupCode string // SIGNUP_CODE: the family code: anyone with it joins family at /join
	// PublicSignup (PUBLIC_SIGNUP) lets anyone sign up at /join without a
	// code, into the public group.
	PublicSignup bool

	// MovedFrom (MOVED_FROM) is the site's old origin, served by this same
	// server while people move their passkeys to BASE_URL. Its host
	// (MovedHost) still signs people in with old passkeys and offers to move
	// them; it takes no new accounts.
	MovedFrom string
	MovedHost string

	// Prudle's clue ranker (backend/clue): an OpenAI-style chat completions
	// api, OpenRouter by default. Without a key and a model nothing is ranked
	// and every night plays at its lights par.
	LLMEndpoint string // LLM_ENDPOINT: the api's base url, before /chat/completions
	LLMAPIKey   string // LLM_API_KEY
	LLMModel    string // LLM_MODEL: the clue-par cutoffs were set with this model; keep it
}

// LLMEnabled is whether the clue ranker runs.
func (c Config) LLMEnabled() bool { return c.LLMAPIKey != "" && c.LLMModel != "" }

// Default is the config with nothing set.
func Default() Config {
	return Config{
		Port:           "8080",
		StaticDir:      "../web/out",
		DatabasePath:   "prulights.db",
		MetricsAddr:    ":2112",
		BaseURL:        "http://localhost:8080",
		ScrapeEnabled:  true,
		ScrapeInterval: 6 * time.Hour,

		PublicRateLimit: 60,
		AuthRateLimit:   30,
		WriteRateLimit:  120,

		LLMEndpoint: "https://openrouter.ai/api/v1",
	}
}

// Load reads the environment over the defaults.
func Load() Config {
	c := Default()
	envString("PORT", &c.Port)
	envString("STATIC_DIR", &c.StaticDir)
	envString("DATABASE_PATH", &c.DatabasePath)
	if s, ok := os.LookupEnv("METRICS_ADDR"); ok {
		c.MetricsAddr = s
	}
	envString("BASE_URL", &c.BaseURL)
	c.BaseURL = strings.TrimRight(c.BaseURL, "/")
	envBool("TRUST_PROXY", &c.TrustProxy)
	envBool("DEV", &c.Dev)
	if t, err := time.Parse(time.RFC3339, os.Getenv("DEV_NOW")); err == nil && c.Dev {
		c.DevNow = t
	}
	envInt("PUBLIC_RATE_LIMIT", &c.PublicRateLimit)
	envInt("AUTH_RATE_LIMIT", &c.AuthRateLimit)
	envInt("WRITE_RATE_LIMIT", &c.WriteRateLimit)
	envBool("PUBLIC_SIGNUP", &c.PublicSignup)
	envBool("SCRAPE_ENABLED", &c.ScrapeEnabled)
	envDuration("SCRAPE_INTERVAL", &c.ScrapeInterval)
	envString("RP_ID", &c.RPID)
	c.SignupCode = strings.TrimSpace(os.Getenv("SIGNUP_CODE"))
	c.MovedFrom = strings.TrimRight(strings.TrimSpace(os.Getenv("MOVED_FROM")), "/")
	envString("LLM_ENDPOINT", &c.LLMEndpoint)
	c.LLMEndpoint = strings.TrimRight(c.LLMEndpoint, "/")
	c.LLMAPIKey = strings.TrimSpace(os.Getenv("LLM_API_KEY"))
	c.LLMModel = strings.TrimSpace(os.Getenv("LLM_MODEL"))
	if s := os.Getenv("RP_ORIGINS"); s != "" {
		for _, o := range strings.Split(s, ",") {
			if o = strings.TrimSpace(o); o != "" {
				c.RPOrigins = append(c.RPOrigins, strings.TrimRight(o, "/"))
			}
		}
	}
	c.Fill()
	return c
}

// Fill derives the passkey settings from BASE_URL when they aren't set.
func (c *Config) Fill() {
	if c.RPID == "" {
		c.RPID = hostOf(c.BaseURL)
	}
	if len(c.RPOrigins) == 0 {
		c.RPOrigins = []string{c.BaseURL}
	}
	if c.MovedFrom != "" && c.MovedHost == "" {
		c.MovedHost = hostOf(c.MovedFrom)
	}
}

// hostOf is the host of an origin, without scheme or port.
func hostOf(origin string) string {
	host := origin
	if i := strings.Index(host, "://"); i >= 0 {
		host = host[i+3:]
	}
	if i := strings.IndexAny(host, ":/"); i >= 0 {
		host = host[:i]
	}
	return host
}

func envString(key string, v *string) {
	if s := os.Getenv(key); s != "" {
		*v = s
	}
}

func envInt(key string, v *int) {
	if s := os.Getenv(key); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			*v = n
		} else {
			slog.Warn("invalid config, using default", "key", key, "value", s, "default", *v)
		}
	}
}

func envDuration(key string, v *time.Duration) {
	if s := os.Getenv(key); s != "" {
		if d, err := time.ParseDuration(s); err == nil && d > 0 {
			*v = d
		} else {
			slog.Warn("invalid config, using default", "key", key, "value", s, "default", *v)
		}
	}
}

func envBool(key string, v *bool) {
	if s := os.Getenv(key); s != "" {
		if b, err := strconv.ParseBool(s); err == nil {
			*v = b
		} else {
			slog.Warn("invalid config, using default", "key", key, "value", s, "default", *v)
		}
	}
}
