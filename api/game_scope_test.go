package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"personae-fasti/internal/domain"
	"personae-fasti/internal/handler"
	"personae-fasti/internal/repo"
	"personae-fasti/internal/service"
)

type gameScopePlayerRepo struct {
	repo.PlayerRepository
}

func (r *gameScopePlayerRepo) GetByToken(_ context.Context, _ string) (*domain.Player, error) {
	return &domain.Player{ID: 12, ExtID: "player"}, nil
}

type gameScopeGameRepo struct {
	repo.GameRepository
}

func (*gameScopeGameRepo) FindPlayerGame(_ context.Context, playerID int, gameExt string, _ bool) (*domain.Game, error) {
	if playerID != 12 {
		return nil, repo.ErrNotFound
	}
	switch gameExt {
	case "game-a":
		return &domain.Game{ID: 1, ExtID: gameExt}, nil
	case "game-b":
		return &domain.Game{ID: 2, ExtID: gameExt}, nil
	default:
		return nil, repo.ErrNotFound
	}
}

type gameScopeRecordRepo struct {
	repo.RecordRepository
	createdIn int
}

func (r *gameScopeRecordRepo) PostRecord(_ context.Context, record *domain.Record) (*domain.Record, error) {
	r.createdIn = record.GameID
	return record, nil
}

func TestGameScopedRecordCreation(t *testing.T) {
	cases := []struct {
		name     string
		path     string
		body     string
		wantCode int
		wantGame int
	}{
		{"game in path", "/game/game-b/record", `{"text":"A record"}`, http.StatusCreated, 2},
		{"non-member", "/game/game-c/record", `{"text":"A record"}`, http.StatusNotFound, 0},
		{"conflicting body", "/game/game-b/record", `{"text":"A record","gameExt":"game-a"}`, http.StatusBadRequest, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			players := &gameScopePlayerRepo{}
			games := &gameScopeGameRepo{}
			records := &gameScopeRecordRepo{}
			gameService := service.NewGameService(players, games, records)
			recordHandler := handler.NewRecordHandler(service.NewRecordService(players, games, records, nil))
			server := &APIServer{router: http.NewServeMux(), auth: service.NewAuthService(nil, players)}
			server.SetHandlers(gameService, nil, nil, nil, recordHandler, nil, nil, nil, nil)
			request := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
			request.Header.Set("Authorization", "Bearer test-token")
			response := httptest.NewRecorder()

			server.router.ServeHTTP(response, request)

			if response.Code != tc.wantCode || records.createdIn != tc.wantGame {
				t.Fatalf("status = %d, game = %d, body = %s", response.Code, records.createdIn, response.Body)
			}
		})
	}
}

func TestGameScopedUploadChecksMembershipBeforeMultipart(t *testing.T) {
	players := &gameScopePlayerRepo{}
	gameService := service.NewGameService(players, &gameScopeGameRepo{}, nil)
	imageHandler := handler.NewImageHandler(nil)
	server := &APIServer{
		router:             http.NewServeMux(),
		auth:               service.NewAuthService(nil, players),
		imageUploadTimeout: time.Second,
	}
	server.SetHandlers(gameService, nil, nil, nil, nil, nil, nil, nil, imageHandler)
	for _, tc := range []struct {
		gameExt  string
		wantCode int
	}{
		{"game-b", http.StatusBadRequest},
		{"game-c", http.StatusNotFound},
	} {
		request := httptest.NewRequest(http.MethodPost, "/game/"+tc.gameExt+"/entity/char/hero/image", strings.NewReader("invalid multipart"))
		request.Header.Set("Authorization", "Bearer test-token")
		response := httptest.NewRecorder()

		server.router.ServeHTTP(response, request)

		if response.Code != tc.wantCode {
			t.Errorf("game %s: status = %d, want %d", tc.gameExt, response.Code, tc.wantCode)
		}
	}
}

func TestRemovedCurrentGameRoutes(t *testing.T) {
	players := &gameScopePlayerRepo{}
	games := service.NewGameService(players, &gameScopeGameRepo{}, nil)
	server := &APIServer{router: http.NewServeMux(), auth: service.NewAuthService(nil, players)}
	server.SetHandlers(games, nil, nil, nil, nil, nil, nil, nil, nil)

	for _, path := range []string{"/records", "/chars", "/quests", "/player/currentGame"} {
		request := httptest.NewRequest(http.MethodGet, path, nil)
		request.Header.Set("Authorization", "Bearer test-token")
		response := httptest.NewRecorder()
		server.router.ServeHTTP(response, request)
		if response.Code != http.StatusNotFound {
			t.Errorf("GET %s: status = %d, want 404", path, response.Code)
		}
	}
}
