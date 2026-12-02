package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	"github.com/vinhnguyenbese-dev/finance-api/internal/repository"
)

var (
	// ErrInvalidCredentials is the one answer to a failed login, so a wrong
	// password and an unknown username look the same.
	ErrInvalidCredentials = errors.New("wrong username or password")
	// ErrInvalidToken covers a missing, malformed, forged, expired, or
	// revoked token.
	ErrInvalidToken = errors.New("invalid or expired token")
)

const (
	// PasswordCost is the bcrypt cost: about a quarter of a second per hash,
	// which slows down password guessing.
	PasswordCost = 12
	// Passwords are 8 to 72 bytes: bcrypt ignores anything past 72.
	minPasswordBytes = 8
	maxPasswordBytes = 72

	tokenIssuer       = "finance-api"
	refreshTokenBytes = 32
)

// AuthRepo is what AuthService needs. *repository.Queries satisfies it.
type AuthRepo interface {
	GetUserByUsername(ctx context.Context, username string) (repository.User, error)
	CreateRefreshToken(ctx context.Context, arg repository.CreateRefreshTokenParams) error
	GetRefreshToken(ctx context.Context, tokenHash string) (repository.RefreshToken, error)
	RevokeRefreshToken(ctx context.Context, arg repository.RevokeRefreshTokenParams) (int64, error)
	RevokeUserRefreshTokens(ctx context.Context, arg repository.RevokeUserRefreshTokensParams) error
}

// AuthConfig holds the signing key and the token lifetimes.
type AuthConfig struct {
	Secret     []byte        // HMAC key for access tokens, at least 32 bytes
	AccessTTL  time.Duration // short: an access token cannot be revoked
	RefreshTTL time.Duration
}

// Tokens is what a login or a refresh hands out.
type Tokens struct {
	AccessToken      string // JWT, HS256
	AccessExpiresAt  time.Time
	RefreshToken     string // random, opaque; only its SHA-256 is stored
	RefreshExpiresAt time.Time
}

// AuthService logs users in and issues tokens: a short-lived JWT access
// token, checked without the database, and a long-lived refresh token, kept
// in the database so it can be revoked.
type AuthService struct {
	repo AuthRepo
	cfg  AuthConfig
	now  func() time.Time
}

// NewAuthService returns an AuthService backed by repo.
func NewAuthService(repo AuthRepo, cfg AuthConfig) *AuthService {
	return &AuthService{repo: repo, cfg: cfg, now: func() time.Time { return time.Now().UTC() }}
}

// HashPassword returns the bcrypt hash of password (cmd/create-user).
func HashPassword(password string) (string, error) {
	if n := len(password); n < minPasswordBytes || n > maxPasswordBytes {
		return "", fmt.Errorf("%w: password must be %d to %d bytes", ErrInvalidInput, minPasswordBytes, maxPasswordBytes)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), PasswordCost)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}
	return string(hash), nil
}

// dummyHash is compared against when the username does not exist, so that
// answer takes as long as a wrong password and does not reveal the name.
var dummyHash = sync.OnceValue(func() []byte {
	h, _ := bcrypt.GenerateFromPassword([]byte("no such user, any password"), PasswordCost)
	return h
})

// Login checks username and password and issues a new pair of tokens.
func (s *AuthService) Login(ctx context.Context, username, password string) (Tokens, error) {
	u, err := s.repo.GetUserByUsername(ctx, strings.TrimSpace(username))
	switch {
	case errors.Is(err, sql.ErrNoRows):
		_ = bcrypt.CompareHashAndPassword(dummyHash(), []byte(password))
		return Tokens{}, ErrInvalidCredentials
	case err != nil:
		return Tokens{}, fmt.Errorf("find user: %w", err)
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)) != nil {
		return Tokens{}, ErrInvalidCredentials
	}
	return s.issue(ctx, u.ID)
}

// Refresh trades a refresh token for a new pair and retires the old one
// (rotation). A token that was already retired coming back means it was
// copied: every session of that user is ended.
func (s *AuthService) Refresh(ctx context.Context, refreshToken string) (Tokens, error) {
	rt, err := s.repo.GetRefreshToken(ctx, hashToken(refreshToken))
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return Tokens{}, ErrInvalidToken
	case err != nil:
		return Tokens{}, fmt.Errorf("find refresh token: %w", err)
	}
	now := s.now()
	if rt.RevokedAt.Valid {
		return Tokens{}, s.revokeAll(ctx, rt.UserID, now)
	}
	if !now.Before(rt.ExpiresAt) {
		return Tokens{}, ErrInvalidToken
	}
	n, err := s.repo.RevokeRefreshToken(ctx, repository.RevokeRefreshTokenParams{RevokedAt: sql.NullTime{Time: now, Valid: true}, ID: rt.ID})
	if err != nil {
		return Tokens{}, fmt.Errorf("revoke refresh token: %w", err)
	}
	if n == 0 { // another request retired it a moment ago: the same token was used twice
		return Tokens{}, s.revokeAll(ctx, rt.UserID, now)
	}
	return s.issue(ctx, rt.UserID)
}

// revokeAll ends every session of user and answers ErrInvalidToken.
func (s *AuthService) revokeAll(ctx context.Context, userID int64, now time.Time) error {
	if err := s.repo.RevokeUserRefreshTokens(ctx, repository.RevokeUserRefreshTokensParams{RevokedAt: sql.NullTime{Time: now, Valid: true}, UserID: userID}); err != nil {
		return fmt.Errorf("revoke sessions: %w", err)
	}
	return ErrInvalidToken
}

// Logout retires a refresh token. An unknown or already retired token is not
// an error: the session is over either way. The access token stays valid
// until it expires, at most AccessTTL.
func (s *AuthService) Logout(ctx context.Context, refreshToken string) error {
	rt, err := s.repo.GetRefreshToken(ctx, hashToken(refreshToken))
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil
	case err != nil:
		return fmt.Errorf("find refresh token: %w", err)
	}
	if _, err := s.repo.RevokeRefreshToken(ctx, repository.RevokeRefreshTokenParams{RevokedAt: sql.NullTime{Time: s.now(), Valid: true}, ID: rt.ID}); err != nil {
		return fmt.Errorf("revoke refresh token: %w", err)
	}
	return nil
}

// VerifyAccess checks an access token's signature (HS256 only), issuer and
// expiry, and returns its user id. It never touches the database.
func (s *AuthService) VerifyAccess(token string) (int64, error) {
	claims := &jwt.RegisteredClaims{}
	_, err := jwt.ParseWithClaims(token, claims, func(*jwt.Token) (any, error) { return s.cfg.Secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(tokenIssuer),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(s.now),
	)
	if err != nil {
		return 0, ErrInvalidToken
	}
	id, err := strconv.ParseInt(claims.Subject, 10, 64)
	if err != nil || id <= 0 {
		return 0, ErrInvalidToken
	}
	return id, nil
}

// issue signs an access token and stores a new refresh token for userID.
func (s *AuthService) issue(ctx context.Context, userID int64) (Tokens, error) {
	now := s.now()
	t := Tokens{AccessExpiresAt: now.Add(s.cfg.AccessTTL), RefreshExpiresAt: now.Add(s.cfg.RefreshTTL)}

	access, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject:   strconv.FormatInt(userID, 10),
		Issuer:    tokenIssuer,
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(t.AccessExpiresAt),
	}).SignedString(s.cfg.Secret)
	if err != nil {
		return Tokens{}, fmt.Errorf("sign access token: %w", err)
	}
	t.AccessToken = access

	raw := make([]byte, refreshTokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return Tokens{}, fmt.Errorf("refresh token: %w", err)
	}
	t.RefreshToken = base64.RawURLEncoding.EncodeToString(raw)
	if err := s.repo.CreateRefreshToken(ctx, repository.CreateRefreshTokenParams{
		UserID: userID, TokenHash: hashToken(t.RefreshToken), ExpiresAt: t.RefreshExpiresAt,
	}); err != nil {
		return Tokens{}, fmt.Errorf("store refresh token: %w", err)
	}
	return t, nil
}

// hashToken is the SHA-256 of a refresh token, hex encoded. A fast hash is
// enough: the token is 256 random bits, nothing to guess.
func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
