package handler

import (
	"net/http"
	"personae-fasti/internal/dto"
	"personae-fasti/internal/mapper"
	e "personae-fasti/internal/pkg/errorutils"
	"personae-fasti/internal/pkg/httputils"
	"personae-fasti/internal/service"
)

type PlayerHandler struct {
	svc *service.PlayerService
}

func NewPlayerHandler(svc *service.PlayerService) *PlayerHandler {
	return &PlayerHandler{svc: svc}
}

// GetPlayerSettings handles GET /player/settings (protected).
func (h *PlayerHandler) GetPlayerSettings(req httputils.RequestData[dto.NoBody]) httputils.Responder {
	player, err := h.svc.GetPlayerSettings(req.Context, req.Player)
	if err != nil {
		return e.ErrToApiError(err)
	}

	invites := make([]dto.GameInvite, 0)
	if len(player.Invites) > 0 {
		playerInvites, err := h.svc.GetPlayerInvites(req.Context, player)
		if err != nil {
			return e.ErrToApiError(err)
		}

		invites = mapper.InviteToGameInviteArray(playerInvites)
	}

	return httputils.Response{Status: http.StatusOK, Body: dto.PlayerSettingsResponse{
		PlayerGames:   mapper.GameToGameBriefArray(player.Games),
		PlayerInvites: invites,
	}}
}

// GetPersonalNote handles GET /notes (protected).
func (h *PlayerHandler) GetPersonalNote(req httputils.RequestData[dto.NoBody]) httputils.Responder {
	note, err := h.svc.GetPersonalNote(req.Context, req.Player)
	if err != nil {
		return e.ErrToApiError(err)
	}

	return httputils.Response{Status: http.StatusOK, Body: dto.PersonalNote{PersonalNote: note}}
}

// UpdatePersonalNote handles PUT /notes (protected).
func (h *PlayerHandler) UpdatePersonalNote(req httputils.RequestData[dto.PersonalNote]) httputils.Responder {
	note, err := h.svc.UpdatePersonalNote(req.Context, req.Player, req.Body.PersonalNote)
	if err != nil {
		return e.ErrToApiError(err)
	}

	return httputils.Response{Status: http.StatusOK, Body: dto.PersonalNote{PersonalNote: note}}
}

// GameInviteAccept handles POST /player/invite/accept/{inviteCode} (protected).
func (h *PlayerHandler) AcceptGameInvite(req httputils.RequestData[dto.NoBody]) httputils.Responder {
	inviteCode := req.Request.PathValue("inviteCode")
	if inviteCode == "" {
		return e.NewApiError(http.StatusBadRequest, "incorrect invite code")
	}

	err := h.svc.AcceptGameInvite(req.Context, req.Player, inviteCode)
	if err != nil {
		return e.ErrToApiError(err)
	}

	return httputils.Response{Status: http.StatusOK, Body: nil}
}

// GameInviteRefuse handles POST /player/invite/refuse/{inviteCode} (protected).
func (h *PlayerHandler) RefuseGameInvite(req httputils.RequestData[dto.NoBody]) httputils.Responder {
	inviteCode := req.Request.PathValue("inviteCode")
	if inviteCode == "" {
		return e.NewApiError(http.StatusBadRequest, "incorrect invite code")
	}

	err := h.svc.RefuseGameInvite(req.Context, req.Player, inviteCode)
	if err != nil {
		return e.ErrToApiError(err)
	}

	return httputils.Response{Status: http.StatusOK, Body: nil}
}
