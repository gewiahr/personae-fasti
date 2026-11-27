package handler

import (
	"net/http"

	"personae-fasti/internal/dto"
	"personae-fasti/internal/mapper"
	e "personae-fasti/internal/pkg/errorutils"
	"personae-fasti/internal/pkg/httputils"
	"personae-fasti/internal/service"
)

type RecordHandler struct {
	svc *service.RecordService
}

func NewRecordHandler(svc *service.RecordService) *RecordHandler {
	return &RecordHandler{svc: svc}
}

// GetPlayerCurrentGameRecords handles GET /records (protected).
func (h *RecordHandler) GetPlayerCurrentGameRecords(req httputils.RequestData[dto.NoBody]) httputils.Responder {
	records, err := h.svc.GetPlayerCurrentGameRecords(req.Context, req.Player, req.Game)
	if err != nil {
		return e.ErrToApiError(err)
	}

	resp := mapper.RecordToRecordFullArray(records, req.Game.Players, req.Game.Quests, req.Game.ExtID)
	return httputils.Response{Status: http.StatusOK, Body: struct {
		Records []dto.RecordFull `json:"records"`
	}{
		Records: resp,
	}}
}

// PostPlayerCurrentGameRecord handles POST /record (protected).
func (h *RecordHandler) PostPlayerCurrentGameRecord(req httputils.RequestData[dto.RecordInsert]) httputils.Responder {
	record, err := h.svc.PostPlayerCurrentGameRecord(req.Context, req.Player, req.Game, &req.Body)
	if err != nil {
		return e.ErrToApiError(err)
	}

	resp := mapper.RecordToRecordFull(*record, req.Game.Players, req.Game.Quests, req.Game.ExtID)
	return httputils.Response{Status: http.StatusCreated, Body: resp}
}

// EditPlayerCurrentGameRecord handles PUT /record (protected).
func (h *RecordHandler) EditPlayerCurrentGameRecord(req httputils.RequestData[dto.RecordUpdate]) httputils.Responder {
	var err error
	req.Body.ExtID, err = resourceExt(req.Request.PathValue("ext"), req.Body.ExtID)
	if err != nil {
		return e.ErrToApiError(err)
	}

	record, err := h.svc.EditPlayerCurrentGameRecord(req.Context, req.Player, req.Game, &req.Body)
	if err != nil {
		return e.ErrToApiError(err)
	}

	resp := mapper.RecordToRecordFull(*record, req.Game.Players, req.Game.Quests, req.Game.ExtID)
	return httputils.Response{Status: http.StatusOK, Body: resp}
}

// DeletePlayerCurrentGameRecord handles DELETE /record/{ext} (protected).
func (h *RecordHandler) DeletePlayerCurrentGameRecord(req httputils.RequestData[dto.NoBody]) httputils.Responder {
	recordExt := req.Request.PathValue("ext")
	if recordExt == "" {
		return e.NewApiError(http.StatusBadRequest, "record ext is invalid")
	}

	err := h.svc.DeletePlayerCurrentGameRecord(req.Context, req.Player, req.Game, recordExt)
	if err != nil {
		return e.ErrToApiError(err)
	}

	return httputils.Response{Status: http.StatusCreated, Body: nil}
}
