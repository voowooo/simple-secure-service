package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
)

// Config holds runtime settings for the API server.
//
// Only the publishable (anon) key is used. The server never needs the database
// password or the service_role key: database calls are made with the caller's
// own access token, so Postgres RLS stays the final authority.
type Config struct {
	Addr           string
	SupabaseURL    string
	PublishableKey string
	CORSOrigin     string
}

func Load() (Config, error) {
	port := strings.TrimSpace(getenv("PORT", "8080"))
	if port == "" {
		port = "8080"
	}
	if !strings.HasPrefix(port, ":") {
		port = ":" + port
	}

	cfg := Config{
		Addr:           port,
		SupabaseURL:    strings.TrimRight(strings.TrimSpace(os.Getenv("SUPABASE_URL")), "/"),
		PublishableKey: strings.TrimSpace(os.Getenv("SUPABASE_PUBLISHABLE_KEY")),
		CORSOrigin:     strings.TrimRight(strings.TrimSpace(getenv("CORS_ORIGIN", "http://localhost:5173")), "/"),
	}

	if cfg.SupabaseURL == "" {
		return Config{}, errors.New("SUPABASE_URL is required")
	}
	if cfg.PublishableKey == "" {
		return Config{}, errors.New("SUPABASE_PUBLISHABLE_KEY is required")
	}
	if cfg.CORSOrigin == "" {
		return Config{}, errors.New("CORS_ORIGIN must not be empty")
	}

	if _, err := url.ParseRequestURI(cfg.SupabaseURL); err != nil {
		return Config{}, fmt.Errorf("SUPABASE_URL: %w", err)
	}

	return cfg, nil
}

func getenv(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		return value
	}
	return fallback
}
