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
	AuthRatePerMin         int
	WriteRatePerMin        int
	RateBurst              int
	MaxBodyBytes           int64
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
		AuthRatePerMin:         10,
		WriteRatePerMin:        60,
		RateBurst:              20,
		MaxBodyBytes:           1 << 20,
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
	if v := os.Getenv("AUTH_RATE_PER_MIN"); v != "" {
		parsed, err := strconv.Atoi(v)
		if err != nil || parsed < 1 {
			return Config{}, errors.New("AUTH_RATE_PER_MIN must be a positive integer")
		}
		cfg.AuthRatePerMin = parsed
	}
	if v := os.Getenv("WRITE_RATE_PER_MIN"); v != "" {
		parsed, err := strconv.Atoi(v)
		if err != nil || parsed < 1 {
			return Config{}, errors.New("WRITE_RATE_PER_MIN must be a positive integer")
		}
		cfg.WriteRatePerMin = parsed
	}
	if v := os.Getenv("RATE_BURST"); v != "" {
		parsed, err := strconv.Atoi(v)
		if err != nil || parsed < 1 {
			return Config{}, errors.New("RATE_BURST must be a positive integer")
		}
		cfg.RateBurst = parsed
	}
	if v := os.Getenv("MAX_BODY_BYTES"); v != "" {
		parsed, err := strconv.ParseInt(v, 10, 64)
		if err != nil || parsed < 1 {
			return Config{}, errors.New("MAX_BODY_BYTES must be a positive integer")
		}
		cfg.MaxBodyBytes = parsed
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
