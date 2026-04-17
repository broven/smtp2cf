package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type Config struct {
	SMTP       SMTPConfig       `yaml:"smtp"`
	Backend    BackendConfig    `yaml:"backend"`
	Cloudflare CloudflareConfig `yaml:"cloudflare"`
	Dev        DevConfig        `yaml:"dev"`
	DB         DBConfig         `yaml:"db"`
	Security   SecurityConfig   `yaml:"security"`
	Log        LogConfig        `yaml:"log"`
}

type SMTPConfig struct {
	Addr             string        `yaml:"addr"`
	Domain           string        `yaml:"domain"`
	ReadTimeout      time.Duration `yaml:"read_timeout"`
	WriteTimeout     time.Duration `yaml:"write_timeout"`
	MaxMessageBytes  int64         `yaml:"max_message_bytes"`
	MaxRecipients    int           `yaml:"max_recipients"`
	TLSCert          string        `yaml:"tls_cert"`
	TLSKey           string        `yaml:"tls_key"`
	AllowInsecureAuth bool         `yaml:"allow_insecure_auth"`
}

type BackendConfig struct {
	Type string `yaml:"type"` // "cloudflare" or "dev"
}

type CloudflareConfig struct {
	APIToken  string        `yaml:"api_token"`
	AccountID string        `yaml:"account_id"`
	Endpoint  string        `yaml:"endpoint"`
	Timeout   time.Duration `yaml:"timeout"`
}

type DevConfig struct {
	MaildropDir string `yaml:"maildrop_dir"`
}

type DBConfig struct {
	Path string `yaml:"path"`
}

type SecurityConfig struct {
	AllowedFromDomains []string      `yaml:"allowed_from_domains"`
	RateLimitPerMin    int           `yaml:"rate_limit_per_min"`
	RateLimitWindow    time.Duration `yaml:"rate_limit_window"`
}

type LogConfig struct {
	Level  string `yaml:"level"`
	Format string `yaml:"format"` // "json" or "text"
}

func Default() *Config {
	return &Config{
		SMTP: SMTPConfig{
			Addr:             ":2525",
			Domain:           "localhost",
			ReadTimeout:      30 * time.Second,
			WriteTimeout:     30 * time.Second,
			MaxMessageBytes:  25 * 1024 * 1024,
			MaxRecipients:    50,
			AllowInsecureAuth: true,
		},
		Backend:    BackendConfig{Type: "dev"},
		Cloudflare: CloudflareConfig{Endpoint: "https://api.cloudflare.com/client/v4", Timeout: 30 * time.Second},
		Dev:        DevConfig{MaildropDir: "./maildrop"},
		DB:         DBConfig{Path: "./smtp2cf.db"},
		Security:   SecurityConfig{RateLimitPerMin: 60, RateLimitWindow: time.Minute},
		Log:        LogConfig{Level: "info", Format: "json"},
	}
}

func Load(path string) (*Config, error) {
	cfg := Default()
	if path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			if !os.IsNotExist(err) {
				return nil, fmt.Errorf("read config: %w", err)
			}
		} else if err := yaml.Unmarshal(data, cfg); err != nil {
			return nil, fmt.Errorf("parse config: %w", err)
		}
	}
	applyEnv(cfg)
	return cfg, nil
}

func applyEnv(c *Config) {
	if v := os.Getenv("SMTP_ADDR"); v != "" {
		c.SMTP.Addr = v
	}
	if v := os.Getenv("SMTP_DOMAIN"); v != "" {
		c.SMTP.Domain = v
	}
	if v := os.Getenv("SMTP_TLS_CERT"); v != "" {
		c.SMTP.TLSCert = v
	}
	if v := os.Getenv("SMTP_TLS_KEY"); v != "" {
		c.SMTP.TLSKey = v
	}
	if v := os.Getenv("BACKEND"); v != "" {
		c.Backend.Type = v
	}
	if v := os.Getenv("CF_API_TOKEN"); v != "" {
		c.Cloudflare.APIToken = v
	}
	if v := os.Getenv("CF_ACCOUNT_ID"); v != "" {
		c.Cloudflare.AccountID = v
	}
	if v := os.Getenv("CF_ENDPOINT"); v != "" {
		c.Cloudflare.Endpoint = v
	}
	if v := os.Getenv("DEV_MAILDROP_DIR"); v != "" {
		c.Dev.MaildropDir = v
	}
	if v := os.Getenv("DB_PATH"); v != "" {
		c.DB.Path = v
	}
	if v := os.Getenv("ALLOWED_FROM_DOMAINS"); v != "" {
		c.Security.AllowedFromDomains = splitTrim(v, ",")
	}
	if v := os.Getenv("RATE_LIMIT_PER_MIN"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			c.Security.RateLimitPerMin = n
		}
	}
	if v := os.Getenv("LOG_LEVEL"); v != "" {
		c.Log.Level = v
	}
	if v := os.Getenv("LOG_FORMAT"); v != "" {
		c.Log.Format = v
	}
}

func splitTrim(s, sep string) []string {
	parts := strings.Split(s, sep)
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// ParseSMTPUsers parses "user1:hash1,user2:hash2" into a map.
// Hashes are bcrypt-encoded passwords.
func ParseSMTPUsers(env string) (map[string]string, error) {
	out := map[string]string{}
	if env == "" {
		return out, nil
	}
	for _, entry := range strings.Split(env, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		idx := strings.Index(entry, ":")
		if idx <= 0 || idx == len(entry)-1 {
			return nil, fmt.Errorf("invalid SMTP_USERS entry: %q (expected user:bcrypt_hash)", entry)
		}
		out[entry[:idx]] = entry[idx+1:]
	}
	return out, nil
}
