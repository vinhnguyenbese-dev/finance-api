package config

import (
	"strings"
	"testing"
	"time"
)

func TestLoad(t *testing.T) {
	tests := []struct {
		name     string
		port     string
		dsn      string
		wantPort string
		wantErr  string
	}{
		{name: "all set", port: "9090", dsn: "u:p@tcp(localhost:3307)/db", wantPort: "9090"},
		{name: "port defaults", port: "", dsn: "u:p@tcp(localhost:3307)/db", wantPort: defaultPort},
		{name: "missing dsn", port: "9090", dsn: "", wantErr: "DB_DSN"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("PORT", tt.port)
			t.Setenv("DB_DSN", tt.dsn)

			cfg, err := Load()

			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("Load() error = %v, want error containing %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Load() unexpected error: %v", err)
			}
			if cfg.Port != tt.wantPort {
				t.Errorf("Port = %q, want %q", cfg.Port, tt.wantPort)
			}
			if cfg.DSN != tt.dsn {
				t.Errorf("DSN = %q, want %q", cfg.DSN, tt.dsn)
			}
		})
	}
}

func TestLoadSummaryInterval(t *testing.T) {
	tests := []struct {
		env     string
		want    time.Duration
		wantErr bool
	}{
		{env: "", want: defaultSummaryInterval},
		{env: "10s", want: 10 * time.Second},
		{env: "soon", wantErr: true},
		{env: "-1m", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.env, func(t *testing.T) {
			t.Setenv("DB_DSN", "u:p@tcp(localhost:3306)/db")
			t.Setenv("SUMMARY_INTERVAL", tt.env)

			cfg, err := Load()
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr && cfg.SummaryInterval != tt.want {
				t.Errorf("SummaryInterval = %v, want %v", cfg.SummaryInterval, tt.want)
			}
		})
	}
}

func TestLoadOllama(t *testing.T) {
	t.Setenv("DB_DSN", "u:p@tcp(localhost:3306)/db")
	t.Setenv("OLLAMA_URL", "")
	t.Setenv("OLLAMA_TIMEOUT", "")
	t.Setenv("AI_MIN_CONFIDENCE", "")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.OllamaURL != "" || cfg.OllamaTimeout != defaultOllamaTimeout || cfg.AIMinConfidence != defaultAIMinConfidence {
		t.Errorf("defaults = %+v", cfg)
	}

	t.Setenv("AI_MIN_CONFIDENCE", "150")
	if _, err := Load(); err == nil {
		t.Error("AI_MIN_CONFIDENCE=150 should fail")
	}
}
