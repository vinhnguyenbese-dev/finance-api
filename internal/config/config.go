// Package config reads the settings that change between environments
// (local machine, Docker Compose, CI) from environment variables.
//
// It only reads os env. Loading a .env file is main's job, so tests can
// control every variable with t.Setenv.
package config

import (
	"fmt"
	"os"
)

const defaultPort = "8080"

// Config holds every setting the API needs at startup.
type Config struct {
	Port string // HTTP port, without the leading colon.
	DSN  string // MySQL data source name.
}

// Load reads Config from environment variables.
// It returns an error naming the variable when a required one is missing.
func Load() (Config, error) {
	cfg := Config{Port: defaultPort}

	if v, ok := os.LookupEnv("PORT"); ok && v != "" {
		cfg.Port = v
	}

	dsn, ok := os.LookupEnv("DB_DSN")
	if !ok || dsn == "" {
		return Config{}, fmt.Errorf("missing required env var DB_DSN")
	}
	cfg.DSN = dsn

	return cfg, nil
}
