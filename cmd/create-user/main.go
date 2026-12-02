// Command create-user creates the account that signs in to finance-api, or
// sets a new password for it. The password is typed twice without echo (or
// read from the first line of a pipe). Saving it ends every session of the
// account, so a token that leaked stops working.
//
//	go run ./cmd/create-user -username vinh
//
// It reads DB_DSN from the environment or .env, like the API.
package main

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql" // registers the "mysql" driver for database/sql
	"github.com/joho/godotenv"
	"golang.org/x/term"

	"github.com/vinhnguyenbese-dev/finance-api/internal/repository"
	"github.com/vinhnguyenbese-dev/finance-api/internal/service"
)

// maxUsername matches users.username VARCHAR(64).
const maxUsername = 64

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "create-user:", err)
		os.Exit(1)
	}
}

func run() error {
	username := flag.String("username", "", "login name (required)")
	flag.Parse()
	name := strings.TrimSpace(*username)
	if name == "" || len(name) > maxUsername {
		return fmt.Errorf("-username is required, at most %d characters", maxUsername)
	}

	if err := godotenv.Load(); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("load .env: %w", err)
	}
	dsn := os.Getenv("DB_DSN")
	if dsn == "" {
		return errors.New("missing env var DB_DSN")
	}

	password, err := readPassword()
	if err != nil {
		return err
	}
	hash, err := service.HashPassword(password)
	if err != nil {
		return err
	}

	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return fmt.Errorf("open db: %w", err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	q := repository.New(db)
	if err := q.UpsertUser(ctx, repository.UpsertUserParams{Username: name, PasswordHash: hash}); err != nil {
		return fmt.Errorf("save account: %w", err)
	}
	u, err := q.GetUserByUsername(ctx, name)
	if err != nil {
		return fmt.Errorf("read account: %w", err)
	}
	if err := q.RevokeUserRefreshTokens(ctx, repository.RevokeUserRefreshTokensParams{
		RevokedAt: sql.NullTime{Time: time.Now().UTC(), Valid: true}, UserID: u.ID,
	}); err != nil {
		return fmt.Errorf("end old sessions: %w", err)
	}
	fmt.Printf("Account %q saved. Its earlier sessions are signed out.\n", u.Username)
	return nil
}

// readPassword asks twice on a terminal, without echo. From a pipe it takes
// the first line, for scripts.
func readPassword() (string, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return "", fmt.Errorf("read password: %w", err)
		}
		return strings.TrimRight(line, "\r\n"), nil
	}
	ask := func(prompt string) (string, error) {
		fmt.Fprint(os.Stderr, prompt)
		b, err := term.ReadPassword(fd)
		fmt.Fprintln(os.Stderr)
		if err != nil {
			return "", fmt.Errorf("read password: %w", err)
		}
		return string(b), nil
	}
	first, err := ask("Password (8 to 72 characters): ")
	if err != nil {
		return "", err
	}
	second, err := ask("Repeat password: ")
	if err != nil {
		return "", err
	}
	if first != second {
		return "", errors.New("the two passwords differ")
	}
	return first, nil
}
