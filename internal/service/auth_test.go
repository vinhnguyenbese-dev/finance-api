package service

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	"github.com/vinhnguyenbese-dev/finance-api/internal/repository"
)

// fakeAuthRepo keeps users and refresh tokens in memory, like the two tables.
type fakeAuthRepo struct {
	users  map[string]repository.User
	tokens map[string]*repository.RefreshToken // by token_hash
	nextID int64
}

func newFakeAuthRepo(t *testing.T, username, password string) *fakeAuthRepo {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost) // fast; the cost is read from the hash
	if err != nil {
		t.Fatal(err)
	}
	return &fakeAuthRepo{
		users:  map[string]repository.User{username: {ID: 7, Username: username, PasswordHash: string(hash)}},
		tokens: map[string]*repository.RefreshToken{},
	}
}

func (f *fakeAuthRepo) GetUserByUsername(_ context.Context, username string) (repository.User, error) {
	u, ok := f.users[username]
	if !ok {
		return repository.User{}, sql.ErrNoRows
	}
	return u, nil
}

func (f *fakeAuthRepo) CreateRefreshToken(_ context.Context, p repository.CreateRefreshTokenParams) error {
	f.nextID++
	f.tokens[p.TokenHash] = &repository.RefreshToken{ID: f.nextID, UserID: p.UserID, TokenHash: p.TokenHash, ExpiresAt: p.ExpiresAt}
	return nil
}

func (f *fakeAuthRepo) GetRefreshToken(_ context.Context, hash string) (repository.RefreshToken, error) {
	rt, ok := f.tokens[hash]
	if !ok {
		return repository.RefreshToken{}, sql.ErrNoRows
	}
	return *rt, nil
}

func (f *fakeAuthRepo) RevokeRefreshToken(_ context.Context, p repository.RevokeRefreshTokenParams) (int64, error) {
	for _, rt := range f.tokens {
		if rt.ID == p.ID && !rt.RevokedAt.Valid {
			rt.RevokedAt = p.RevokedAt
			return 1, nil
		}
	}
	return 0, nil
}

func (f *fakeAuthRepo) RevokeUserRefreshTokens(_ context.Context, p repository.RevokeUserRefreshTokensParams) error {
	for _, rt := range f.tokens {
		if rt.UserID == p.UserID && !rt.RevokedAt.Valid {
			rt.RevokedAt = p.RevokedAt
		}
	}
	return nil
}

var testSecret = []byte("0123456789abcdef0123456789abcdef")

// newTestAuth returns an AuthService whose clock the test moves with *now.
func newTestAuth(repo AuthRepo, now *time.Time) *AuthService {
	s := NewAuthService(repo, AuthConfig{Secret: testSecret, AccessTTL: 15 * time.Minute, RefreshTTL: 30 * 24 * time.Hour})
	s.now = func() time.Time { return *now }
	return s
}

func TestAuthLogin(t *testing.T) {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	repo := newFakeAuthRepo(t, "vinh", "correct horse")
	s := newTestAuth(repo, &now)

	tok, err := s.Login(context.Background(), "vinh", "correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if !tok.AccessExpiresAt.Equal(now.Add(15*time.Minute)) || !tok.RefreshExpiresAt.Equal(now.Add(30*24*time.Hour)) {
		t.Errorf("expiries = %v, %v", tok.AccessExpiresAt, tok.RefreshExpiresAt)
	}
	if id, err := s.VerifyAccess(tok.AccessToken); err != nil || id != 7 {
		t.Errorf("VerifyAccess = %d, %v; want user 7", id, err)
	}
	// Only the SHA-256 of the refresh token is stored, never the token.
	sum := sha256.Sum256([]byte(tok.RefreshToken))
	if _, ok := repo.tokens[hex.EncodeToString(sum[:])]; !ok || len(repo.tokens) != 1 {
		t.Errorf("stored tokens = %v, want only the hash of the issued one", repo.tokens)
	}
	if _, ok := repo.tokens[tok.RefreshToken]; ok {
		t.Error("the raw refresh token is stored")
	}
}

func TestAuthLoginRejects(t *testing.T) {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	s := newTestAuth(newFakeAuthRepo(t, "vinh", "correct horse"), &now)
	for _, tt := range []struct{ user, pass string }{
		{"vinh", "wrong"},
		{"nobody", "correct horse"}, // same error: no hint that the name exists
		{"vinh", ""},
	} {
		if _, err := s.Login(context.Background(), tt.user, tt.pass); !errors.Is(err, ErrInvalidCredentials) {
			t.Errorf("Login(%q, %q) err = %v, want ErrInvalidCredentials", tt.user, tt.pass, err)
		}
	}
}

func TestAuthVerifyAccessRejects(t *testing.T) {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	s := newTestAuth(newFakeAuthRepo(t, "vinh", "correct horse"), &now)
	tok, err := s.Login(context.Background(), "vinh", "correct horse")
	if err != nil {
		t.Fatal(err)
	}
	sign := func(m jwt.SigningMethod, key any, c jwt.RegisteredClaims) string {
		s, err := jwt.NewWithClaims(m, c).SignedString(key)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	valid := jwt.RegisteredClaims{Subject: "7", Issuer: "finance-api", ExpiresAt: jwt.NewNumericDate(now.Add(time.Minute))}
	noExpiry := valid
	noExpiry.ExpiresAt = nil
	otherIssuer := valid
	otherIssuer.Issuer = "someone-else"

	tests := map[string]string{
		"empty":        "",
		"garbage":      "not.a.jwt",
		"tampered":     tok.AccessToken[:len(tok.AccessToken)-2] + "xx",
		"other secret": sign(jwt.SigningMethodHS256, []byte("another secret, 32 bytes long!!!"), valid),
		"alg none":     sign(jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, valid),
		"no expiry":    sign(jwt.SigningMethodHS256, testSecret, noExpiry),
		"other issuer": sign(jwt.SigningMethodHS256, testSecret, otherIssuer),
		"subject not id": sign(jwt.SigningMethodHS256, testSecret, jwt.RegisteredClaims{Subject: "vinh", Issuer: "finance-api",
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Minute))}),
	}
	for name, token := range tests {
		if _, err := s.VerifyAccess(token); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("%s: err = %v, want ErrInvalidToken", name, err)
		}
	}

	now = now.Add(16 * time.Minute) // past the 15-minute access token
	if _, err := s.VerifyAccess(tok.AccessToken); !errors.Is(err, ErrInvalidToken) {
		t.Errorf("expired: err = %v, want ErrInvalidToken", err)
	}
}

// Refresh gives a new pair and retires the old refresh token. Sending a
// retired token again means it leaked: every session of the account ends.
func TestAuthRefreshRotatesAndCatchesReuse(t *testing.T) {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	s := newTestAuth(newFakeAuthRepo(t, "vinh", "correct horse"), &now)
	ctx := context.Background()
	first, err := s.Login(ctx, "vinh", "correct horse")
	if err != nil {
		t.Fatal(err)
	}

	now = now.Add(20 * time.Minute) // the access token has expired, the refresh token has not
	second, err := s.Refresh(ctx, first.RefreshToken)
	if err != nil {
		t.Fatal(err)
	}
	if second.RefreshToken == first.RefreshToken || second.AccessToken == first.AccessToken {
		t.Fatal("refresh returned the same tokens")
	}
	if id, err := s.VerifyAccess(second.AccessToken); err != nil || id != 7 {
		t.Errorf("new access token: %d, %v", id, err)
	}

	if _, err := s.Refresh(ctx, first.RefreshToken); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("reused token err = %v, want ErrInvalidToken", err)
	}
	if _, err := s.Refresh(ctx, second.RefreshToken); !errors.Is(err, ErrInvalidToken) {
		t.Errorf("after reuse, the newest token err = %v, want ErrInvalidToken", err)
	}
}

func TestAuthRefreshRejects(t *testing.T) {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	s := newTestAuth(newFakeAuthRepo(t, "vinh", "correct horse"), &now)
	ctx := context.Background()
	tok, err := s.Login(ctx, "vinh", "correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Refresh(ctx, "unknown"); !errors.Is(err, ErrInvalidToken) {
		t.Errorf("unknown token err = %v", err)
	}
	now = now.Add(31 * 24 * time.Hour)
	if _, err := s.Refresh(ctx, tok.RefreshToken); !errors.Is(err, ErrInvalidToken) {
		t.Errorf("expired token err = %v", err)
	}
}

func TestAuthLogout(t *testing.T) {
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	s := newTestAuth(newFakeAuthRepo(t, "vinh", "correct horse"), &now)
	ctx := context.Background()
	tok, err := s.Login(ctx, "vinh", "correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Logout(ctx, tok.RefreshToken); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Refresh(ctx, tok.RefreshToken); !errors.Is(err, ErrInvalidToken) {
		t.Errorf("refresh after logout err = %v, want ErrInvalidToken", err)
	}
	if err := s.Logout(ctx, "unknown"); err != nil {
		t.Errorf("logout of an unknown token err = %v, want nil", err)
	}
}

func TestHashPassword(t *testing.T) {
	for _, bad := range []string{"", "short", strings.Repeat("x", 73)} {
		if _, err := HashPassword(bad); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("HashPassword(len %d) err = %v, want ErrInvalidInput", len(bad), err)
		}
	}
	hash, err := HashPassword("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte("correct horse")) != nil {
		t.Error("hash does not match the password")
	}
}
