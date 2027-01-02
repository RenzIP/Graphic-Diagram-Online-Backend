package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// RateLimitConfig holds per-scope rate limit settings (requests per minute).
type RateLimitConfig struct {
	Global   int // 100/min default
	Write    int // 30/min default
	Export   int // 10/min default
	Login    int // attempts per minute per IP/identifier (default 10)
	Register int // attempts per minute per IP/identifier (default 5)
}

// Config holds all application configuration loaded from environment variables.
type Config struct {
	// Server
	Port string
	Env  string // development | staging | production

	// Supabase/PostgreSQL
	DatabaseURL string

	// JWT (self-signed)
	JWTSecret       string
	AccessTokenTTL  time.Duration
	RefreshTokenTTL time.Duration

	// OAuth — Google. RedirectURI is optional; when empty it falls back to
	// BackendURL + /api/auth/google/callback (the original behaviour).
	GoogleClientID     string
	GoogleClientSecret string
	GoogleRedirectURI  string

	// OAuth — GitHub. RedirectURI is optional; when empty it falls back to
	// BackendURL + /api/auth/github/callback (the original behaviour).
	GitHubClientID     string
	GitHubClientSecret string
	GitHubRedirectURI  string

	// Redis
	RedisURL string

	// CORS / OAuth
	FrontendURL string
	BackendURL  string // Full base URL of the backend, e.g. https://REGION.cloudfunctions.net/gradiol-api

	// Rate Limits
	RateLimits RateLimitConfig

	// Logging
	LogLevel  string // debug | info | warn | error
	LogFormat string // json | text
}

// Load reads environment variables and returns a validated Config.
// Returns an error if required variables are missing in production.
func Load() (*Config, error) {
	loadDotEnv()

	cfg := &Config{
		Port:               getEnv("PORT", "8080"),
		Env:                getEnv("ENV", "development"),
		DatabaseURL:        getEnv("SUPABASE_DATABASE_URL", getEnv("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/gradiol")),
		JWTSecret:          getEnv("JWT_SECRET", "dev-secret-change-me"),
		AccessTokenTTL:     time.Duration(getEnvInt("JWT_ACCESS_TTL_MINUTES", 15)) * time.Minute,
		RefreshTokenTTL:    time.Duration(getEnvInt("JWT_REFRESH_TTL_HOURS", 168)) * time.Hour,
		GoogleClientID:     getEnv("GOOGLE_CLIENT_ID", ""),
		GoogleClientSecret: getEnv("GOOGLE_CLIENT_SECRET", ""),
		GoogleRedirectURI:  getEnv("GOOGLE_REDIRECT_URI", ""),
		GitHubClientID:     getEnv("GITHUB_CLIENT_ID", ""),
		GitHubClientSecret: getEnv("GITHUB_CLIENT_SECRET", ""),
		GitHubRedirectURI:  getEnv("GITHUB_REDIRECT_URI", ""),
		RedisURL:           getEnv("REDIS_URL", "redis://localhost:6379"),
		FrontendURL:        getEnv("FRONTEND_URL", "http://localhost:3000"),
		BackendURL:         getEnv("BACKEND_URL", "http://localhost:8080"),
		RateLimits: RateLimitConfig{
			Global:   getEnvInt("RATE_LIMIT_GLOBAL", 100),
			Write:    getEnvInt("RATE_LIMIT_WRITE", 30),
			Export:   getEnvInt("RATE_LIMIT_EXPORT", 10),
			Login:    getEnvInt("RATE_LIMIT_LOGIN", 10),
			Register: getEnvInt("RATE_LIMIT_REGISTER", 5),
		},
		LogLevel:  getEnv("LOG_LEVEL", "debug"),
		LogFormat: getEnv("LOG_FORMAT", "text"),
	}

	// JWT_SECRET must never be empty or the built-in development default,
	// regardless of ENV (development, staging, or production).
	if err := validateJWTSecret(cfg.JWTSecret); err != nil {
		return nil, err
	}

	// Fail fast in production if critical config is missing
	if cfg.Env == "production" {
		if cfg.DatabaseURL == "" {
			return nil, fmt.Errorf("SUPABASE_DATABASE_URL or DATABASE_URL is required in production")
		}
	}

	return cfg, nil
}

// IsDevelopment returns true when running in development mode.
func (c *Config) IsDevelopment() bool {
	return c.Env == "development"
}

func validateJWTSecret(secret string) error {
	if strings.TrimSpace(secret) == "" || secret == "dev-secret-change-me" {
		return fmt.Errorf("JWT_SECRET is required and must not be the default value")
	}
	return nil
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if i, err := strconv.Atoi(v); err == nil {
			return i
		}
	}
	return fallback
}

func loadDotEnv() {
	// GRADIOL_ENV_FILE lets a dev process launched from an arbitrary working
	// directory load the real .env explicitly. godotenv.Load never overrides
	// variables already set in the process environment, so explicit values
	// (including OAuth credentials injected by a test runner) still win.
	if override := os.Getenv("GRADIOL_ENV_FILE"); override != "" {
		if _, err := os.Stat(override); err == nil {
			_ = godotenv.Load(override)
			return
		}
	}
	for _, path := range []string{".env", "backend/.env", "../.env", "../../.env"} {
		if _, err := os.Stat(path); err == nil {
			_ = godotenv.Load(path)
			return
		}
	}
}
