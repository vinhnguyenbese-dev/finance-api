// Package config reads the settings that change between environments
// (local machine, Docker Compose, CI) from environment variables.
//
// It only reads os env. Loading a .env file is main's job, so tests can
// control every variable with t.Setenv.
package config

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"time"
)

const (
	defaultPort              = "8080"
	defaultSummaryInterval   = time.Hour
	defaultGmailSyncInterval = 10 * time.Minute
	defaultAccessTokenTTL    = 15 * time.Minute
	defaultRefreshTokenTTL   = 30 * 24 * time.Hour
	minJWTSecretBytes        = 32 // 256 bits, the size of an HS256 key
)

// Config holds every setting the API needs at startup.
type Config struct {
	Port string // HTTP port, without the leading colon.
	DSN  string // MySQL data source name.

	// SummaryInterval is how often the monthly summary job runs.
	SummaryInterval time.Duration

	Auth  Auth
	Gmail Gmail
}

// Auth holds the sign-in settings. Every page and API route except /health,
// /swagger, /auth/* and /gmail/push needs a token, so JWT_SECRET is required.
type Auth struct {
	JWTSecret  []byte        // HMAC key that signs access tokens
	AccessTTL  time.Duration // lifetime of an access token
	RefreshTTL time.Duration // lifetime of a refresh token
}

// Gmail holds the settings for reading transfer receipts from Gmail. Without
// a token file the Gmail sync is off; without a topic, push is off.
type Gmail struct {
	CredentialsFile string        // OAuth client ("Desktop app") from Google Cloud
	TokenFile       string        // written by cmd/gmail-auth
	Sender          string        // only mails from this address are receipts
	FirstQuery      string        // Gmail search for the first sync
	SyncInterval    time.Duration // how often the scheduled sync runs

	PubSubTopic        string // projects/<id>/topics/<name> that Gmail publishes to
	PushAudience       string // audience of the push subscription's token
	PushServiceAccount string // account the push subscription signs its token with
}

// Enabled reports whether receipts are read from Gmail.
func (g Gmail) Enabled() bool { return g.TokenFile != "" }

// PushEnabled reports whether Gmail notifies the API through Pub/Sub.
func (g Gmail) PushEnabled() bool { return g.PubSubTopic != "" }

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

	auth, err := loadAuth()
	if err != nil {
		return Config{}, err
	}
	cfg.Auth = auth

	gmail, err := loadGmail()
	if err != nil {
		return Config{}, err
	}
	cfg.Gmail = gmail

	return cfg, nil
}

// loadAuth reads JWT_SECRET and the token lifetimes.
func loadAuth() (Auth, error) {
	a := Auth{AccessTTL: defaultAccessTokenTTL, RefreshTTL: defaultRefreshTokenTTL}
	secret := os.Getenv("JWT_SECRET")
	if secret == "" {
		return Auth{}, fmt.Errorf("missing required env var JWT_SECRET (a random string of at least %d bytes)", minJWTSecretBytes)
	}
	if len(secret) < minJWTSecretBytes {
		return Auth{}, fmt.Errorf("env var JWT_SECRET must be at least %d bytes, got %d", minJWTSecretBytes, len(secret))
	}
	a.JWTSecret = []byte(secret)
	if err := durationEnv("ACCESS_TOKEN_TTL", &a.AccessTTL); err != nil {
		return Auth{}, err
	}
	if err := durationEnv("REFRESH_TOKEN_TTL", &a.RefreshTTL); err != nil {
		return Auth{}, err
	}
	if a.RefreshTTL <= a.AccessTTL {
		return Auth{}, fmt.Errorf("env var REFRESH_TOKEN_TTL (%s) must be longer than ACCESS_TOKEN_TTL (%s)", a.RefreshTTL, a.AccessTTL)
	}
	return a, nil
}

// loadGmail reads the GMAIL_* variables. A half-configured feature is an
// error at startup rather than a silent "off".
func loadGmail() (Gmail, error) {
	g := Gmail{
		CredentialsFile:    os.Getenv("GMAIL_CREDENTIALS_FILE"),
		TokenFile:          os.Getenv("GMAIL_TOKEN_FILE"),
		Sender:             os.Getenv("GMAIL_SENDER"),
		FirstQuery:         os.Getenv("GMAIL_FIRST_QUERY"),
		SyncInterval:       defaultGmailSyncInterval,
		PubSubTopic:        os.Getenv("GMAIL_PUBSUB_TOPIC"),
		PushAudience:       os.Getenv("GMAIL_PUSH_AUDIENCE"),
		PushServiceAccount: os.Getenv("GMAIL_PUSH_SERVICE_ACCOUNT"),
	}
	if err := durationEnv("GMAIL_SYNC_INTERVAL", &g.SyncInterval); err != nil {
		return Gmail{}, err
	}

	push := map[string]string{
		"GMAIL_PUBSUB_TOPIC": g.PubSubTopic, "GMAIL_PUSH_AUDIENCE": g.PushAudience,
		"GMAIL_PUSH_SERVICE_ACCOUNT": g.PushServiceAccount,
	}
	if g.PubSubTopic != "" || g.PushAudience != "" || g.PushServiceAccount != "" {
		if err := requireAll(push); err != nil {
			return Gmail{}, fmt.Errorf("gmail push: %w", err)
		}
		if !strings.HasPrefix(g.PubSubTopic, "projects/") || !strings.Contains(g.PubSubTopic, "/topics/") {
			return Gmail{}, fmt.Errorf("env var GMAIL_PUBSUB_TOPIC must look like projects/<id>/topics/<name>, got %q", g.PubSubTopic)
		}
		if !g.Enabled() {
			return Gmail{}, fmt.Errorf("gmail push needs the Gmail sync: set GMAIL_TOKEN_FILE")
		}
	}

	if !g.Enabled() {
		return g, nil
	}
	if err := requireAll(map[string]string{"GMAIL_CREDENTIALS_FILE": g.CredentialsFile, "GMAIL_SENDER": g.Sender}); err != nil {
		return Gmail{}, fmt.Errorf("gmail sync: %w", err)
	}
	if g.FirstQuery == "" {
		g.FirstQuery = "from:" + g.Sender + " newer_than:3d"
	}
	return g, nil
}

// requireAll returns an error naming every empty variable in vars.
func requireAll(vars map[string]string) error {
	var missing []string
	for name, v := range vars {
		if v == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	slices.Sort(missing)
	return fmt.Errorf("missing env var %s", strings.Join(missing, ", "))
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
