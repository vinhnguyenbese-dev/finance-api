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
			t.Setenv("JWT_SECRET", testJWTSecret)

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
			t.Setenv("JWT_SECRET", testJWTSecret)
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

func TestLoadGmail(t *testing.T) {
	const sync = "token=secrets/token.json creds=secrets/credentials.json sender=receipts@bank.example"
	const push = "topic=projects/p/topics/gmail audience=https://api.example/gmail/push sa=push@p.iam.gserviceaccount.com"
	tests := []struct {
		name    string
		env     string // space-separated key=value; keys: token creds sender query interval topic audience sa
		wantErr string
		check   func(t *testing.T, g Gmail)
	}{
		{name: "nothing set: Gmail off", env: "", check: func(t *testing.T, g Gmail) {
			if g.Enabled() || g.PushEnabled() {
				t.Errorf("Gmail = %+v, want off", g)
			}
		}},
		{name: "sync with defaults", env: sync, check: func(t *testing.T, g Gmail) {
			if !g.Enabled() || g.PushEnabled() || g.FirstQuery != "from:receipts@bank.example newer_than:3d" || g.SyncInterval != defaultGmailSyncInterval {
				t.Errorf("Gmail = %+v", g)
			}
		}},
		{name: "own query and interval", env: sync + " query=from:x interval=1h", check: func(t *testing.T, g Gmail) {
			if g.FirstQuery != "from:x" || g.SyncInterval != time.Hour {
				t.Errorf("Gmail = %+v", g)
			}
		}},
		{name: "sync without sender", env: "token=t creds=c", wantErr: "GMAIL_SENDER"},
		{name: "sync without credentials", env: "token=t sender=s@x", wantErr: "GMAIL_CREDENTIALS_FILE"},
		{name: "bad interval", env: sync + " interval=soon", wantErr: "GMAIL_SYNC_INTERVAL"},
		{name: "push", env: sync + " " + push, check: func(t *testing.T, g Gmail) {
			if !g.PushEnabled() || g.PubSubTopic != "projects/p/topics/gmail" || g.PushAudience != "https://api.example/gmail/push" || g.PushServiceAccount != "push@p.iam.gserviceaccount.com" {
				t.Errorf("Gmail = %+v", g)
			}
		}},
		{name: "push half configured", env: sync + " topic=projects/p/topics/gmail", wantErr: "GMAIL_PUSH_AUDIENCE"},
		{name: "push without sync", env: push, wantErr: "GMAIL_TOKEN_FILE"},
		{name: "topic is not a full name", env: sync + " " + strings.Replace(push, "projects/p/topics/gmail", "gmail", 1), wantErr: "GMAIL_PUBSUB_TOPIC"},
	}
	keys := map[string]string{
		"token": "GMAIL_TOKEN_FILE", "creds": "GMAIL_CREDENTIALS_FILE", "sender": "GMAIL_SENDER",
		"query": "GMAIL_FIRST_QUERY", "interval": "GMAIL_SYNC_INTERVAL", "topic": "GMAIL_PUBSUB_TOPIC",
		"audience": "GMAIL_PUSH_AUDIENCE", "sa": "GMAIL_PUSH_SERVICE_ACCOUNT",
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("DB_DSN", "u:p@tcp(localhost:3306)/db")
			t.Setenv("JWT_SECRET", testJWTSecret)
			for _, name := range keys {
				t.Setenv(name, "")
			}
			for _, kv := range strings.Fields(tt.env) {
				k, v, _ := strings.Cut(kv, "=")
				t.Setenv(keys[k], v)
			}

			cfg, err := Load()

			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want one naming %s", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			tt.check(t, cfg.Gmail)
		})
	}
}

const testJWTSecret = "0123456789abcdef0123456789abcdef"

func TestLoadAuth(t *testing.T) {
	tests := []struct {
		name                    string
		secret, access, refresh string
		wantAccess, wantRefresh time.Duration
		wantErr                 string
	}{
		{name: "defaults", secret: testJWTSecret, wantAccess: 15 * time.Minute, wantRefresh: 30 * 24 * time.Hour},
		{name: "custom lifetimes", secret: testJWTSecret, access: "5m", refresh: "168h", wantAccess: 5 * time.Minute, wantRefresh: 168 * time.Hour},
		{name: "no secret", wantErr: "JWT_SECRET"},
		{name: "short secret", secret: "too short", wantErr: "at least 32"},
		{name: "bad lifetime", secret: testJWTSecret, access: "soon", wantErr: "ACCESS_TOKEN_TTL"},
		{name: "refresh not longer than access", secret: testJWTSecret, access: "1h", refresh: "30m", wantErr: "REFRESH_TOKEN_TTL"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("DB_DSN", "u:p@tcp(localhost:3306)/db")
			t.Setenv("JWT_SECRET", tt.secret)
			t.Setenv("ACCESS_TOKEN_TTL", tt.access)
			t.Setenv("REFRESH_TOKEN_TTL", tt.refresh)

			cfg, err := Load()
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want one mentioning %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if string(cfg.Auth.JWTSecret) != tt.secret || cfg.Auth.AccessTTL != tt.wantAccess || cfg.Auth.RefreshTTL != tt.wantRefresh {
				t.Errorf("auth = %+v", cfg.Auth)
			}
		})
	}
}
