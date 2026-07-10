package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	defaultJWTSecret     = "development-only-secret-change-me"
	defaultAdminPassword = "admin123"
)

type Config struct {
	Environment   string
	Port          int
	CORSOrigin    string
	DatabasePath  string
	JWTSecret     string
	TokenTTL      time.Duration
	AdminUsername string
	AdminPassword string
}

func Load() (Config, error) {
	port, err := strconv.Atoi(strings.TrimSpace(env("PORT", "8080")))
	if err != nil || port < 1 || port > 65535 {
		return Config{}, fmt.Errorf("PORT must be between 1 and 65535")
	}
	tokenTTL, err := time.ParseDuration(strings.TrimSpace(env("TOKEN_TTL", "24h")))
	if err != nil || tokenTTL <= 0 {
		return Config{}, fmt.Errorf("TOKEN_TTL must be a positive duration")
	}

	cfg := Config{
		Environment:   strings.ToLower(strings.TrimSpace(env("APP_ENV", "development"))),
		Port:          port,
		CORSOrigin:    strings.TrimSpace(env("CORS_ORIGIN", "http://localhost:5173")),
		DatabasePath:  strings.TrimSpace(env("DATABASE_PATH", "./data/t-get.db")),
		JWTSecret:     env("JWT_SECRET", defaultJWTSecret),
		TokenTTL:      tokenTTL,
		AdminUsername: strings.TrimSpace(env("ADMIN_USERNAME", "admin")),
		AdminPassword: env("ADMIN_PASSWORD", defaultAdminPassword),
	}
	if cfg.Environment == "" {
		return Config{}, fmt.Errorf("APP_ENV cannot be empty")
	}
	if cfg.CORSOrigin == "" || strings.ContainsAny(cfg.CORSOrigin, "\r\n") {
		return Config{}, fmt.Errorf("CORS_ORIGIN is invalid")
	}
	if cfg.DatabasePath == "" {
		return Config{}, fmt.Errorf("DATABASE_PATH cannot be empty")
	}
	if cfg.AdminUsername == "" || utf8.RuneCountInString(cfg.AdminUsername) > 50 {
		return Config{}, fmt.Errorf("ADMIN_USERNAME must be between 1 and 50 characters")
	}
	if cfg.AdminPassword == "" || len(cfg.AdminPassword) > 72 {
		return Config{}, fmt.Errorf("ADMIN_PASSWORD must be between 1 and 72 bytes")
	}
	if cfg.JWTSecret == "" {
		return Config{}, fmt.Errorf("JWT_SECRET cannot be empty")
	}
	if cfg.Environment == "production" {
		if len(cfg.JWTSecret) < 32 || cfg.JWTSecret == defaultJWTSecret {
			return Config{}, fmt.Errorf("JWT_SECRET must be at least 32 bytes and changed for production")
		}
		if utf8.RuneCountInString(cfg.AdminPassword) < 12 || cfg.AdminPassword == defaultAdminPassword {
			return Config{}, fmt.Errorf("ADMIN_PASSWORD must be at least 12 characters and changed for production")
		}
	}
	return cfg, nil
}

func env(name, fallback string) string {
	if value, ok := os.LookupEnv(name); ok {
		return value
	}
	return fallback
}
