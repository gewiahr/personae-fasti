package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"testing"
	"time"

	"personae-fasti/configs"
	"personae-fasti/internal/domain"
	e "personae-fasti/internal/pkg/errorutils"
	"personae-fasti/internal/repo"
)

type tokenPlayerRepoStub struct {
	repo.PlayerRepository
	hash   string
	player *domain.Player
	err    error
}

type sessionPlayerRepoStub struct {
	repo.PlayerRepository
	session *domain.AuthSession
	refresh *domain.RefreshToken
	access  *domain.Token
	oldHash string
}

func (r *sessionPlayerRepoStub) CreateAuthSession(_ context.Context, session *domain.AuthSession, refresh *domain.RefreshToken, access *domain.Token) error {
	r.session, r.refresh, r.access = session, refresh, access
	return nil
}

func (r *sessionPlayerRepoStub) RotateRefreshToken(_ context.Context, oldHash string, next *domain.RefreshToken, access *domain.Token) (*domain.Player, string, time.Time, error) {
	r.oldHash, r.refresh, r.access = oldHash, next, access
	return &domain.Player{ID: 12}, r.session.ExtID, r.session.ExpiresAt, nil
}

func TestSessionTokensAreHashedAndRotated(t *testing.T) {
	players := &sessionPlayerRepoStub{}
	auth := NewAuthService(&configs.AuthConfig{AccessTokenLifetimeMinutes: 5, SessionLifetimeDays: 7}, players)
	started := time.Now()
	pair, err := auth.CreateSession(context.Background(), &domain.Player{ID: 12})
	if err != nil {
		t.Fatal(err)
	}
	refreshHash := sha256.Sum256([]byte(pair.Refresh))
	accessHash := sha256.Sum256([]byte(pair.Access))
	if players.refresh.TokenHash != hex.EncodeToString(refreshHash[:]) || players.access.TokenHash != hex.EncodeToString(accessHash[:]) || pair.SessionExt == "" {
		t.Fatal("session tokens were not stored as hashes")
	}
	if players.access.ExpiresAt.Before(started.Add(5*time.Minute)) || players.access.ExpiresAt.After(time.Now().Add(5*time.Minute)) ||
		players.session.ExpiresAt.Before(started.Add(7*24*time.Hour)) || players.session.ExpiresAt.After(time.Now().Add(7*24*time.Hour)) {
		t.Fatal("configured token lifetimes were not applied")
	}
	_, rotated, err := auth.RefreshSession(context.Background(), pair.Refresh)
	if err != nil {
		t.Fatal(err)
	}
	if players.oldHash != hex.EncodeToString(refreshHash[:]) || rotated.Refresh == pair.Refresh || rotated.Access == pair.Access || rotated.SessionExt != pair.SessionExt {
		t.Fatal("refresh did not rotate both tokens within the same session")
	}
}

func (r *tokenPlayerRepoStub) GetByToken(_ context.Context, hash string) (*domain.Player, error) {
	r.hash = hash
	return r.player, r.err
}

func TestAuthenticateToken(t *testing.T) {
	cases := []struct {
		name     string
		token    string
		player   *domain.Player
		repoErr  error
		wantType error
	}{
		{name: "valid", token: "valid-token", player: &domain.Player{ID: 12}},
		{name: "empty", wantType: e.ErrUnauthorized},
		{name: "unknown, expired or revoked", token: "bad-token", repoErr: e.NewNotFoundError(""), wantType: e.ErrUnauthorized},
		{name: "database failure", token: "token", repoErr: errors.New("db unavailable"), wantType: e.ErrInternal},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			players := &tokenPlayerRepoStub{player: tc.player, err: tc.repoErr}
			player, err := NewAuthService(nil, players).AuthenticateToken(context.Background(), tc.token)
			if tc.wantType == nil {
				if err != nil || player != tc.player {
					t.Fatalf("player = %v, error = %v", player, err)
				}
			} else {
				var appErr *e.AppError
				if player != nil || !errors.As(err, &appErr) || appErr.Type != tc.wantType {
					t.Fatalf("player = %v, error = %v", player, err)
				}
			}
			if tc.token != "" {
				hash := sha256.Sum256([]byte(tc.token))
				if players.hash != hex.EncodeToString(hash[:]) {
					t.Fatal("repository did not receive token hash")
				}
			} else if players.hash != "" {
				t.Fatal("empty token reached repository")
			}
		})
	}
}
