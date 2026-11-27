package handler

import (
	"net/http"
	"personae-fasti/internal/dto"
	"personae-fasti/internal/mapper"
	e "personae-fasti/internal/pkg/errorutils"
	"personae-fasti/internal/pkg/httputils"
	"personae-fasti/internal/service"
	"strconv"
)

type GameHandler struct {
	svc *service.GameService
}

func NewGameHandler(svc *service.GameService) *GameHandler {
	return &GameHandler{svc: svc}
}

func (h *GameHandler) GetPlayerGameByExt(req httputils.RequestData[dto.NoBody]) httputils.Responder {
	return httputils.Response{Status: http.StatusOK, Body: mapper.GameToGameFull(req.Game)}
}

func (h *GameHandler) FindResourceGame(req httputils.RequestData[dto.NoBody]) httputils.Responder {
	game, err := h.svc.FindResourceGame(req.Context, req.Player.ID, req.Query.Get("type"), req.Query.Get("ext"))
	if err != nil {
		return e.ErrToApiError(err)
	}
	return httputils.Response{Status: http.StatusOK, Body: dto.ResourceGame{GameExt: game.ExtID, Title: game.Name}}
}

// CreateNewGame handles POST /game (protected).
func (h *GameHandler) CreateNewGame(req httputils.RequestData[dto.GameCreate]) httputils.Responder {
	game, err := h.svc.CreateGame(req.Context, req.Player, req.Body.Title)
	if err != nil {
		return e.ErrToApiError(err)
	}

	currentGameFull := mapper.GameToGameFull(game)
	return httputils.Response{Status: http.StatusCreated, Body: currentGameFull}
}

// EditGame handles PUT /game (protected).
func (h *GameHandler) EditGame(req httputils.RequestData[dto.GameUpdate]) httputils.Responder {
	if req.Game != nil && req.Body.Ext != "" && req.Body.Ext != req.Game.ExtID {
		return e.NewApiError(http.StatusBadRequest, "Идентификатор игры в теле запроса не совпадает с адресом")
	}
	game, err := h.svc.EditGame(req.Context, req.Player, req.Game, &req.Body)
	if err != nil {
		return e.ErrToApiError(err)
	}

	currentGameFull := mapper.GameToGameFull(game)
	return httputils.Response{Status: http.StatusCreated, Body: currentGameFull}
}

// StartNewGameSession handles POST /game/session/new (protected).
func (h *GameHandler) StartNewGameSession(req httputils.RequestData[dto.NoBody]) httputils.Responder {
	session, err := h.svc.StartNewGameSession(req.Context, req.Player, req.Game)
	if err != nil {
		return e.ErrToApiError(err)
	}

	currentGameSessionBrief := mapper.SessionToSessionBrief(session)
	return httputils.Response{Status: http.StatusCreated, Body: currentGameSessionBrief}
}

// EditGameSession handles PATCH /game/session (protected).
func (h *GameHandler) EditGameSession(req httputils.RequestData[dto.SessionUpdate]) httputils.Responder {
	if rawNumber := req.Request.PathValue("number"); rawNumber != "" {
		number, err := strconv.Atoi(rawNumber)
		if err != nil || number < 0 || (req.Body.BodyNumber != nil && *req.Body.BodyNumber != number) {
			return e.NewApiError(http.StatusBadRequest, "Некорректный номер сессии")
		}
		req.Body.Number = number
	} else if req.Body.BodyNumber != nil {
		req.Body.Number = *req.Body.BodyNumber
	} else {
		return e.NewApiError(http.StatusBadRequest, "Укажите номер сессии")
	}
	session, err := h.svc.EditGameSession(req.Context, req.Player, req.Game, &req.Body)
	if err != nil {
		return e.ErrToApiError(err)
	}

	currentGameSessionBrief := mapper.SessionToSessionBrief(session)
	return httputils.Response{Status: http.StatusCreated, Body: currentGameSessionBrief}
}

// RemoveLastGameSession handles DELETE /game/session/remove (protected).
func (h *GameHandler) RemoveLastGameSession(req httputils.RequestData[dto.NoBody]) httputils.Responder {
	err := h.svc.RemoveLastGameSession(req.Context, req.Player, req.Game)
	if err != nil {
		return e.ErrToApiError(err)
	}

	return httputils.Response{Status: http.StatusCreated, Body: nil}
}

// InvitePlayer handles POST /game/invite/{username} (protected).
func (h *GameHandler) InvitePlayer(req httputils.RequestData[dto.NoBody]) httputils.Responder {
	username := req.Request.PathValue("username")
	if username == "" {
		return e.NewApiError(http.StatusBadRequest, "error parsing username: username is invalid")
	}

	err := h.svc.InvitePlayer(req.Context, req.Player, req.Game, username)
	if err != nil {
		return e.ErrToApiError(err)
	}

	return httputils.Response{Status: http.StatusCreated, Body: nil}
}

// RemovePlayerInvite handles DELETE /game/invite/{username} (protected).
func (h *GameHandler) RemovePlayerInvite(req httputils.RequestData[dto.NoBody]) httputils.Responder {
	username := req.Request.PathValue("username")
	if username == "" {
		return e.NewApiError(http.StatusBadRequest, "error parsing username: username is invalid")
	}

	err := h.svc.RemoveInvite(req.Context, req.Player, req.Game, username)
	if err != nil {
		return e.ErrToApiError(err)
	}

	return httputils.Response{Status: http.StatusOK, Body: nil}
}

// PutGameSettings handles PUT /game/settings (protected).
func (h *GameHandler) PutGameSettings(req httputils.RequestData[dto.GameSettingsUpdate]) httputils.Responder {
	currentGame, err := h.svc.UpdateGameSettings(req.Context, req.Player, req.Game, &req.Body)
	if err != nil {
		return e.ErrToApiError(err)
	}

	currentGameInfo := mapper.GameToGameFull(currentGame)
	return httputils.Response{Status: http.StatusOK, Body: currentGameInfo}
}
