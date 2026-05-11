// Package config загружает конфигурацию сервиса из флагов командной строки
// и переменных окружения.
package config

import (
	"errors"
	"flag"
	"os"
)

// Config — итоговая конфигурация сервиса.
type Config struct {
	// RunAddress — адрес и порт, на котором слушает HTTP-сервер.
	RunAddress string
	// DatabaseURI — DSN PostgreSQL.
	DatabaseURI string
	// AccrualSystemAddress — базовый URL внешней системы расчёта начислений.
	AccrualSystemAddress string
	// JWTSecret — секрет для подписи JWT-токенов.
	JWTSecret string
}

// Load читает конфигурацию: сначала флаги, затем переменные окружения
// (переменные окружения имеют приоритет, если заданы).
func Load() (*Config, error) {
	cfg := &Config{}

	fs := flag.NewFlagSet("gophermart", flag.ContinueOnError)
	fs.StringVar(&cfg.RunAddress, "a", ":8080", "HTTP server address")
	fs.StringVar(&cfg.DatabaseURI, "d", "", "PostgreSQL connection URI")
	fs.StringVar(&cfg.AccrualSystemAddress, "r", "", "Accrual system base URL")

	if err := fs.Parse(os.Args[1:]); err != nil {
		return nil, err
	}

	if v, ok := os.LookupEnv("RUN_ADDRESS"); ok && v != "" {
		cfg.RunAddress = v
	}
	if v, ok := os.LookupEnv("DATABASE_URI"); ok && v != "" {
		cfg.DatabaseURI = v
	}
	if v, ok := os.LookupEnv("ACCRUAL_SYSTEM_ADDRESS"); ok && v != "" {
		cfg.AccrualSystemAddress = v
	}
	if v, ok := os.LookupEnv("JWT_SECRET"); ok && v != "" {
		cfg.JWTSecret = v
	}
	if cfg.JWTSecret == "" {
		cfg.JWTSecret = "change-me-in-production"
	}

	if cfg.DatabaseURI == "" {
		return nil, errors.New("DATABASE_URI (or -d) is required")
	}
	if cfg.AccrualSystemAddress == "" {
		return nil, errors.New("ACCRUAL_SYSTEM_ADDRESS (or -r) is required")
	}

	return cfg, nil
}
