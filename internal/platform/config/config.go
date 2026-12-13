package config

import (
	"errors"
	"os"
	"strconv"
	"time"
)

type Config struct {
	DatabaseURL            string
	HTTPAddr               string
	AppEnv                 string
	SessionCookieName      string
	CookieSecure           bool
	ExposeResetToken       bool
	SessionIdleTimeout     time.Duration
	SessionAbsoluteTimeout time.Duration
	LoginMaxFailures       int
	LoginLockout           time.Duration
	ResetTokenTTL          time.Duration
}

func Load() (Config, error) {
	cfg := Config{
		DatabaseURL:            os.Getenv("DATABASE_URL"),
		HTTPAddr:               envDefault("HTTP_ADDR", ":8080"),
		AppEnv:                 envDefault("APP_ENV", "development"),
		SessionCookieName:      envDefault("SESSION_COOKIE_NAME", "peopleos_session"),
		SessionIdleTimeout:     30 * time.Minute,
		SessionAbsoluteTimeout: 12 * time.Hour,
		LoginMaxFailures:       5,
		LoginLockout:           15 * time.Minute,
		ResetTokenTTL:          30 * time.Minute,
		ExposeResetToken:       false,
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}
	if v := os.Getenv("COOKIE_SECURE"); v != "" {
		secure, err := strconv.ParseBool(v)
		if err != nil {
			return Config{}, errors.New("COOKIE_SECURE must be a boolean")
		}
		cfg.CookieSecure = secure
	}
	if v := os.Getenv("RESET_TOKEN_TTL"); v != "" {
		ttl, err := time.ParseDuration(v)
		if err != nil || ttl <= 0 {
			return Config{}, errors.New("RESET_TOKEN_TTL must be a positive duration")
		}
		cfg.ResetTokenTTL = ttl
	}
	if v := os.Getenv("EXPOSE_RESET_TOKEN"); v != "" {
		expose, err := strconv.ParseBool(v)
		if err != nil {
			return Config{}, errors.New("EXPOSE_RESET_TOKEN must be a boolean")
		}
		cfg.ExposeResetToken = expose
	}
	return cfg, nil
}

func envDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
