// Package config loads runtime configuration from the environment.
package config

import (
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Port        string
	DatabaseURL string
	DBMaxConns  int32
	LogLevel    slog.Level

	// CORSAllowedOrigins is empty by default, which leaves the CORS middleware
	// out of the chain entirely. Only a development client served from its own
	// origin — the Flutter app running in Chrome — needs it; the debug web
	// client reaches the API through the Vite proxy and stays same-origin.
	CORSAllowedOrigins []string
}

// Load reads configuration from the environment. It fails fast rather than
// falling back to a default database, so a misconfigured deployment crashes at
// startup where it is obvious instead of serving errors under load.
func Load() (Config, error) {
	cfg := Config{
		Port:        envOr("PORT", "8080"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
		DBMaxConns:  10,
		LogLevel:    slog.LevelInfo,
	}

	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}

	if raw := os.Getenv("DB_MAX_CONNS"); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 32)
		if err != nil || n < 1 {
			return Config{}, fmt.Errorf("DB_MAX_CONNS must be a positive integer, got %q", raw)
		}
		cfg.DBMaxConns = int32(n)
	}

	if raw := os.Getenv("LOG_LEVEL"); raw != "" {
		if err := cfg.LogLevel.UnmarshalText([]byte(strings.ToUpper(raw))); err != nil {
			return Config{}, fmt.Errorf("invalid LOG_LEVEL %q: %w", raw, err)
		}
	}

	// Origins are matched exactly, so each one must carry its scheme and port
	// exactly as the browser sends it, e.g. http://localhost:5173. No wildcard
	// is supported on purpose: this only exists for local development, and a
	// deployment that sets it to "*" would be worse than one that never set it.
	if raw := os.Getenv("CORS_ALLOWED_ORIGINS"); raw != "" {
		for _, origin := range strings.Split(raw, ",") {
			if origin = strings.TrimSpace(origin); origin != "" {
				cfg.CORSAllowedOrigins = append(cfg.CORSAllowedOrigins, origin)
			}
		}
	}

	return cfg, nil
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
