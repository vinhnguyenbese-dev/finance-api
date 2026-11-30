// Package config reads the settings that change between environments
// (local machine, Docker Compose, CI) from environment variables.
//
// It only reads os env. Loading a .env file is main's job, so tests can
// control every variable with t.Setenv.
package config

import (
	"fmt"
	"os"
	"time"
)

const (
	defaultPort            = "8080"
	defaultSummaryInterval = time.Hour
)

// Config holds every setting the API needs at startup.
type Config struct {
	Port string // HTTP port, without the leading colon.
	DSN  string // MySQL data source name.

	// SummaryInterval is how often the monthly summary job runs.
	SummaryInterval time.Duration
}

// Load reads Config from environment variables.
// It returns an error naming the variable when a required one is missing.
func Load() (Config, error) {
	cfg := Config{
		Port:            defaultPort,
		SummaryInterval: defaultSummaryInterval,
	}

	if v, ok := os.LookupEnv("PORT"); ok && v != "" {
		cfg.Port = v
	}

	dsn, ok := os.LookupEnv("DB_DSN")
	if !ok || dsn == "" {
		return Config{}, fmt.Errorf("missing required env var DB_DSN")
	}
	cfg.DSN = dsn

	if err := durationEnv("SUMMARY_INTERVAL", &cfg.SummaryInterval); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

// durationEnv overwrites *dst with env var name when it is set, e.g. "10s" or "1h".
func durationEnv(name string, dst *time.Duration) error {
	v, ok := os.LookupEnv(name)
	if !ok || v == "" {
		return nil
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		return fmt.Errorf("env var %s must be a positive duration like 10s or 1h, got %q", name, v)
	}
	*dst = d
	return nil
}
