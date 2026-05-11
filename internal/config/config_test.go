package config

import (
	"os"
	"testing"
)

// resetArgs восстанавливает os.Args после теста.
func resetArgs(t *testing.T) {
	t.Helper()
	orig := os.Args
	t.Cleanup(func() { os.Args = orig })
}

func TestLoadFromFlags(t *testing.T) {
	resetArgs(t)
	os.Args = []string{"gophermart",
		"-a", ":9000",
		"-d", "postgres://x",
		"-r", "http://accrual:8080",
	}
	// Очищаем переменные окружения на время теста.
	t.Setenv("RUN_ADDRESS", "")
	t.Setenv("DATABASE_URI", "")
	t.Setenv("ACCRUAL_SYSTEM_ADDRESS", "")
	t.Setenv("JWT_SECRET", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.RunAddress != ":9000" {
		t.Errorf("RunAddress=%s", cfg.RunAddress)
	}
	if cfg.DatabaseURI != "postgres://x" {
		t.Errorf("DatabaseURI=%s", cfg.DatabaseURI)
	}
	if cfg.AccrualSystemAddress != "http://accrual:8080" {
		t.Errorf("Accrual=%s", cfg.AccrualSystemAddress)
	}
	if cfg.JWTSecret == "" {
		t.Errorf("JWTSecret must have default")
	}
}

func TestEnvOverridesFlags(t *testing.T) {
	resetArgs(t)
	os.Args = []string{"gophermart", "-a", ":9000", "-d", "flag-dsn", "-r", "flag-url"}
	t.Setenv("RUN_ADDRESS", ":7777")
	t.Setenv("DATABASE_URI", "env-dsn")
	t.Setenv("ACCRUAL_SYSTEM_ADDRESS", "env-url")
	t.Setenv("JWT_SECRET", "topsecret")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.RunAddress != ":7777" {
		t.Errorf("RunAddress=%s", cfg.RunAddress)
	}
	if cfg.DatabaseURI != "env-dsn" {
		t.Errorf("DatabaseURI=%s", cfg.DatabaseURI)
	}
	if cfg.AccrualSystemAddress != "env-url" {
		t.Errorf("Accrual=%s", cfg.AccrualSystemAddress)
	}
	if cfg.JWTSecret != "topsecret" {
		t.Errorf("JWTSecret=%s", cfg.JWTSecret)
	}
}

func TestLoadMissingDatabase(t *testing.T) {
	resetArgs(t)
	os.Args = []string{"gophermart", "-r", "http://x"}
	t.Setenv("DATABASE_URI", "")
	t.Setenv("ACCRUAL_SYSTEM_ADDRESS", "")

	if _, err := Load(); err == nil {
		t.Fatal("expected error when DATABASE_URI is missing")
	}
}

func TestLoadMissingAccrual(t *testing.T) {
	resetArgs(t)
	os.Args = []string{"gophermart", "-d", "postgres://x"}
	t.Setenv("DATABASE_URI", "")
	t.Setenv("ACCRUAL_SYSTEM_ADDRESS", "")

	if _, err := Load(); err == nil {
		t.Fatal("expected error when ACCRUAL_SYSTEM_ADDRESS is missing")
	}
}
