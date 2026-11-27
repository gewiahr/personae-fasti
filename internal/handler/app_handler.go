package handler

import (
	"net/http"

	"personae-fasti/internal/dto"
	e "personae-fasti/internal/pkg/errorutils"
	"personae-fasti/internal/pkg/httputils"
	"personae-fasti/internal/service"
)

type AppHandler struct {
	svc   *service.AppService
	games *service.GameService
}

func NewAppHandler(svc *service.AppService, games *service.GameService) *AppHandler {
	return &AppHandler{svc: svc, games: games}
}

// PostFeedback handles POST /feedback (protected)
func (h *AppHandler) PostFeedback(req httputils.RequestData[dto.ServiceFeedback]) httputils.Responder {
	gameID := 0
	if req.Body.GameExt != "" {
		game, err := h.games.ResolveGame(req.Context, req.Player.ID, req.Body.GameExt)
		if err != nil {
			return e.ErrToApiError(err)
		}
		gameID = game.ID
	}

	_, err := h.svc.PostFeedback(req.Context, req.Player.ID, gameID, req.Body.Type, req.Body.Text)
	if err != nil {
		return e.ErrToApiError(err)
	}

	return httputils.Response{Status: http.StatusCreated, Body: nil}
}
