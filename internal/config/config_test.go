package config

import (
	"strings"
	"testing"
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
