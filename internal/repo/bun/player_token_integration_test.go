package bunrepo_test

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"os"
	"testing"
	"time"

	e "personae-fasti/internal/pkg/errorutils"
	bunrepo "personae-fasti/internal/repo/bun"
	"personae-fasti/internal/service"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"
	"github.com/uptrace/bun/driver/pgdriver"
)

// The optional DSN must point to a PostgreSQL database that permits temporary tables.
func TestTokenAuthenticationPostgres(t *testing.T) {
	dsn := os.Getenv("STORYSHARD_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("STORYSHARD_TEST_DATABASE_URL is not configured")
	}
	sqlDB := sql.OpenDB(pgdriver.NewConnector(pgdriver.WithDSN(dsn)))
	sqlDB.SetMaxOpenConns(1)
	db := bun.NewDB(sqlDB, pgdialect.New())
	t.Cleanup(func() { _ = db.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	statements := []string{
		`CREATE TEMP TABLE player (id integer PRIMARY KEY, ext text, username text, email text, password_hash text, personal_note text, telegram_id bigint, "registeredTime" timestamptz, "lastActionTime" timestamptz, deleted timestamptz)`,
		`CREATE TEMP TABLE player_reg_data (player_id integer PRIMARY KEY, username_set boolean)`,
		`CREATE TEMP TABLE auth_session (id BIGSERIAL PRIMARY KEY, ext text NOT NULL UNIQUE, player_id integer NOT NULL, expires_at timestamptz NOT NULL, revoked boolean NOT NULL DEFAULT false)`,
		`CREATE TEMP TABLE refresh_token (id BIGSERIAL PRIMARY KEY, session_id bigint NOT NULL, token_hash text NOT NULL UNIQUE, used_at timestamptz)`,
		`CREATE TEMP TABLE tokens (id BIGSERIAL PRIMARY KEY, player_id integer, token_hash text, expires_at timestamptz, created_at timestamptz DEFAULT CURRENT_TIMESTAMP, revoked boolean DEFAULT false, session_id bigint)`,
		`INSERT INTO player (id, ext, username, email, password_hash, personal_note, telegram_id) VALUES (1, 'player', 'player', '', '', '', 0)`,
		`INSERT INTO player_reg_data (player_id, username_set) VALUES (1, true)`,
	}
	for _, statement := range statements {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("prepare temporary authentication tables: %v", err)
		}
	}
	tokenHash := func(token string) string {
		hash := sha256.Sum256([]byte(token))
		return hex.EncodeToString(hash[:])
	}
	for i, token := range []struct {
		value   string
		expires time.Time
		revoked bool
	}{
		{"valid", time.Now().Add(time.Hour), false},
		{"other-session", time.Now().Add(time.Hour), false},
		{"expired", time.Now().Add(-time.Hour), false},
		{"revoked", time.Now().Add(time.Hour), true},
	} {
		if _, err := db.ExecContext(ctx, `INSERT INTO tokens (id, player_id, token_hash, expires_at, revoked) VALUES (?, 1, ?, ?, ?)`, i+1, tokenHash(token.value), token.expires, token.revoked); err != nil {
			t.Fatalf("insert token: %v", err)
		}
	}
	auth := service.NewAuthService(nil, bunrepo.NewPlayerRepo(db))
	for _, tc := range []struct {
		name  string
		valid bool
	}{{"valid", true}, {"expired", false}, {"revoked", false}, {"missing", false}} {
		t.Run(tc.name, func(t *testing.T) {
			player, err := auth.AuthenticateToken(ctx, tc.name)
			if tc.valid {
				if err != nil || player == nil || player.ID != 1 {
					t.Fatalf("valid token: player = %v, error = %v", player, err)
				}
				return
			}
			var appErr *e.AppError
			if player != nil || !errors.As(err, &appErr) || appErr.Type != e.ErrUnauthorized {
				t.Fatalf("invalid token: player = %v, error = %v", player, err)
			}
		})
	}
	var expiredRevoked bool
	if err := db.NewSelect().Table("tokens").Column("revoked").
		Where("token_hash = ?", tokenHash("expired")).Scan(ctx, &expiredRevoked); err != nil {
		t.Fatalf("read expired token status: %v", err)
	}
	if !expiredRevoked {
		t.Fatal("expired token was not revoked")
	}
	if err := auth.RevokeToken(ctx, 1, "valid"); err != nil {
		t.Fatalf("revoke token: %v", err)
	}
	if _, err := auth.AuthenticateToken(ctx, "valid"); err == nil {
		t.Fatal("revoked token was accepted")
	}
	if _, err := auth.AuthenticateToken(ctx, "other-session"); err != nil {
		t.Fatalf("other session rejected: %v", err)
	}
	if _, err := db.ExecContext(ctx, `SELECT setval(pg_get_serial_sequence('tokens', 'id'), 100)`); err != nil {
		t.Fatal(err)
	}
	player, err := auth.AuthenticateToken(ctx, "other-session")
	if err != nil {
		t.Fatal(err)
	}
	pair, err := auth.CreateSession(ctx, player)
	if err != nil {
		t.Fatal(err)
	}
	_, rotated, err := auth.RefreshSession(ctx, pair.Refresh)
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if rotated.Refresh == pair.Refresh || rotated.SessionExt != pair.SessionExt {
		t.Fatal("refresh token or session identity mismatch")
	}
	if _, err := auth.AuthenticateToken(ctx, rotated.Access); err != nil {
		t.Fatalf("rotated access: %v", err)
	}
	if _, _, err := auth.RefreshSession(ctx, pair.Refresh); err == nil {
		t.Fatal("replayed refresh token accepted")
	}
	if _, err := auth.AuthenticateToken(ctx, rotated.Access); err == nil {
		t.Fatal("replayed refresh did not revoke session")
	}
	if _, err := auth.AuthenticateToken(ctx, "other-session"); err != nil {
		t.Fatalf("other session rejected: %v", err)
	}
}
