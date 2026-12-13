package config

import (
	"testing"
	"time"
)

func TestLoadDefaults(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTPAddr != ":8080" {
		t.Fatalf("addr = %q", cfg.HTTPAddr)
	}
	if cfg.SessionIdleTimeout != 30*time.Minute {
		t.Fatalf("idle = %v", cfg.SessionIdleTimeout)
	}
	if cfg.SessionAbsoluteTimeout != 12*time.Hour {
		t.Fatalf("absolute = %v", cfg.SessionAbsoluteTimeout)
	}
	if cfg.LoginMaxFailures != 5 || cfg.LoginLockout != 15*time.Minute {
		t.Fatalf("lockout = %d/%v", cfg.LoginMaxFailures, cfg.LoginLockout)
	}
	if cfg.ExposeResetToken {
		t.Fatal("reset token must not be exposed unless explicitly enabled")
	}
}

func TestLoadExposesResetTokenOnlyWhenEnabled(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("EXPOSE_RESET_TOKEN", "true")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.ExposeResetToken {
		t.Fatal("expected reset token exposure when EXPOSE_RESET_TOKEN=true")
	}
}

func TestLoadRejectsInvalidExposeResetToken(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("EXPOSE_RESET_TOKEN", "yes-please")
	if _, err := Load(); err == nil {
		t.Fatal("want error")
	}
}

func TestLoadRequiresDatabaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	_, err := Load()
	if err == nil {
		t.Fatal("want error")
	}
}
