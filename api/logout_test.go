package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"personae-fasti/internal/domain"
	"personae-fasti/internal/handler"
	e "personae-fasti/internal/pkg/errorutils"
	"personae-fasti/internal/repo"
	"personae-fasti/internal/service"
)

type logoutPlayerRepo struct {
	repo.PlayerRepository
	tokens    map[string]bool
	revokeErr error
}

func (r *logoutPlayerRepo) GetByToken(_ context.Context, hash string) (*domain.Player, error) {
	if !r.tokens[hash] {
		return nil, e.NewNotFoundError("")
	}
	return &domain.Player{ID: 7}, nil
}

func (r *logoutPlayerRepo) RevokeToken(_ context.Context, playerID int, hash string) error {
	if r.revokeErr != nil {
		return r.revokeErr
	}
	if playerID == 7 {
		r.tokens[hash] = false
	}
	return nil
}

func (r *logoutPlayerRepo) RevokeAccessSession(_ context.Context, hash string) error {
	if r.revokeErr != nil {
		return r.revokeErr
	}
	r.tokens[hash] = false
	return nil
}

func TestLogoutReportsRevokeFailure(t *testing.T) {
	sum := sha256.Sum256([]byte("first"))
	players := &logoutPlayerRepo{tokens: map[string]bool{hex.EncodeToString(sum[:]): true}, revokeErr: errors.New("db unavailable")}
	auth := service.NewAuthService(nil, players)
	request := httptest.NewRequest(http.MethodPost, "/logout", nil)
	request.Header.Set("Authorization", "Web first")
	response := httptest.NewRecorder()
	Adapt(handler.NewAuthHandler(auth).Logout).ServeHTTP(response, request)
	if response.Code != http.StatusInternalServerError {
		t.Fatalf("logout status = %d", response.Code)
	}
	if _, err := auth.AuthenticateToken(context.Background(), "first"); err != nil {
		t.Fatalf("token unexpectedly revoked: %v", err)
	}
}

func TestLogoutRevokesOnlyCurrentToken(t *testing.T) {
	hash := func(token string) string {
		sum := sha256.Sum256([]byte(token))
		return hex.EncodeToString(sum[:])
	}
	players := &logoutPlayerRepo{tokens: map[string]bool{hash("first"): true, hash("second"): true}}
	auth := service.NewAuthService(nil, players)
	logout := Adapt(handler.NewAuthHandler(auth).Logout)
	request := httptest.NewRequest(http.MethodPost, "/logout", nil)
	request.Header.Set("Authorization", "Web first")
	response := httptest.NewRecorder()
	logout.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("logout status = %d", response.Code)
	}
	if _, err := auth.AuthenticateToken(context.Background(), "first"); err == nil {
		t.Fatal("revoked token was accepted")
	}
	if _, err := auth.AuthenticateToken(context.Background(), "second"); err != nil {
		t.Fatalf("other session rejected: %v", err)
	}
}
