// Package config reads the settings that change between environments
// (local machine, Docker Compose, CI) from environment variables.
//
// It only reads os env. Loading a .env file is main's job, so tests can
// control every variable with t.Setenv.
package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

const (
	defaultPort            = "8080"
	defaultSummaryInterval = time.Hour
	defaultOllamaModel     = "qwen2.5:3b"
	defaultOllamaTimeout   = 5 * time.Second
	defaultAIMinConfidence = 70
)

// Config holds every setting the API needs at startup.
type Config struct {
	Port string // HTTP port, without the leading colon.
	DSN  string // MySQL data source name.

	// SummaryInterval is how often the monthly summary job runs.
	SummaryInterval time.Duration

	// OllamaURL enables the AI categorizer; empty turns it off.
	// Local: http://localhost:11434. In Docker: http://host.docker.internal:11434.
	OllamaURL       string
	OllamaModel     string
	OllamaTimeout   time.Duration
	AIMinConfidence int // 0-100; AI guesses below it are not assigned
}

// Load reads Config from environment variables.
// It returns an error naming the variable when a required one is missing.
func Load() (Config, error) {
	cfg := Config{
		Port:            defaultPort,
		SummaryInterval: defaultSummaryInterval,
		OllamaModel:     defaultOllamaModel,
		OllamaTimeout:   defaultOllamaTimeout,
		AIMinConfidence: defaultAIMinConfidence,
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
	if err := durationEnv("OLLAMA_TIMEOUT", &cfg.OllamaTimeout); err != nil {
		return Config{}, err
	}
	cfg.OllamaURL = os.Getenv("OLLAMA_URL")
	if v := os.Getenv("OLLAMA_MODEL"); v != "" {
		cfg.OllamaModel = v
	}
	if v := os.Getenv("AI_MIN_CONFIDENCE"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > 100 {
			return Config{}, fmt.Errorf("env var AI_MIN_CONFIDENCE must be a number from 0 to 100, got %q", v)
		}
		cfg.AIMinConfidence = n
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
