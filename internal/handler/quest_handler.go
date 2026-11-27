package handler

import (
	"net/http"
	"personae-fasti/internal/dto"
	"personae-fasti/internal/mapper"
	e "personae-fasti/internal/pkg/errorutils"
	"personae-fasti/internal/pkg/httputils"
	"personae-fasti/internal/service"
)

type QuestHandler struct {
	svc *service.QuestService
}

func NewQuestHandler(svc *service.QuestService) *QuestHandler {
	return &QuestHandler{svc: svc}
}

// GetPlayerCurrentGameQuests handles GET /quests (protected).
func (h *QuestHandler) GetPlayerCurrentGameQuests(req httputils.RequestData[dto.NoBody]) httputils.Responder {
	quests, err := h.svc.GetPlayerCurrentGameQuests(req.Context, req.Player, req.Game)
	if err != nil {
		return e.ErrToApiError(err)
	}

	return httputils.Response{Status: http.StatusOK, Body: struct {
		Quests []dto.QuestBrief `json:"quests"`
	}{
		Quests: mapper.QuestToQuestBriefArray(quests, req.Game.ExtID),
	}}
}

// GetPlayerCurrentGameQuestByExt handles GET /quest/{ext} (protected).
func (h *QuestHandler) GetPlayerCurrentGameQuestByExt(req httputils.RequestData[dto.NoBody]) httputils.Responder {
	quest, err := h.svc.GetPlayerCurrentGameQuestByExt(req.Context, req.Player, req.Game, req.Request.PathValue("ext"))
	if err != nil {
		return e.ErrToApiError(err)
	}

	questFull := mapper.QuestToQuestFullInfo(quest, req.Game.ExtID)

	return httputils.Response{Status: http.StatusOK, Body: dto.QuestPage{
		Quest:   *questFull,
		Tasks:   mapper.TaskToTaskFullInfoArray(quest.Tasks, req.Game.ExtID),
		Records: mapper.RecordToRecordFullArray(quest.Records, req.Game.Players, req.Game.Quests, req.Game.ExtID),
	}}
}

// PostPlayerCurrentGameQuest handles POST /quest (protected).
func (h *QuestHandler) PostPlayerCurrentGameQuest(req httputils.RequestData[dto.QuestCreateData]) httputils.Responder {
	quest, err := h.svc.PostPlayerCurrentGameQuest(req.Context, req.Player, req.Game, &req.Body)
	if err != nil {
		return e.ErrToApiError(err)
	}

	questFull := mapper.QuestToQuestFullInfo(quest, req.Game.ExtID)
	return httputils.Response{Status: http.StatusCreated, Body: dto.QuestPage{
		Quest:   *questFull,
		Tasks:   mapper.TaskToTaskFullInfoArray(quest.Tasks, req.Game.ExtID),
		Records: mapper.RecordToRecordFullArray(quest.Records, req.Game.Players, req.Game.Quests, req.Game.ExtID),
	}}
}

// EditPlayerCurrentGameQuest handles PUT /quest (protected).
func (h *QuestHandler) EditPlayerCurrentGameQuest(req httputils.RequestData[dto.QuestUpdateData]) httputils.Responder {
	var err error
	req.Body.Quest.ExtID, err = resourceExt(req.Request.PathValue("ext"), req.Body.Quest.ExtID)
	if err != nil {
		return e.ErrToApiError(err)
	}

	quest, err := h.svc.EditPlayerCurrentGameQuest(req.Context, req.Player, req.Game, &req.Body)
	if err != nil {
		return e.ErrToApiError(err)
	}

	questFull := mapper.QuestToQuestFullInfo(quest, req.Game.ExtID)
	return httputils.Response{Status: http.StatusCreated, Body: dto.QuestPage{
		Quest:   *questFull,
		Tasks:   mapper.TaskToTaskFullInfoArray(quest.Tasks, req.Game.ExtID),
		Records: mapper.RecordToRecordFullArray(quest.Records, req.Game.Players, req.Game.Quests, req.Game.ExtID),
	}}
}

// CompletePlayerCurrentGameQuest handles PATCH /quest/{id}/complete (protected).
func (h *QuestHandler) CompletePlayerCurrentGameQuest(req httputils.RequestData[dto.NoBody]) httputils.Responder {
	quest, err := h.svc.FinishPlayerCurrentGameQuest(req.Context, req.Player, req.Game, req.Request.PathValue("ext"), true)
	if err != nil {
		return e.ErrToApiError(err)
	}

	questFull := mapper.QuestToQuestFullInfo(quest, req.Game.ExtID)

	return httputils.Response{Status: http.StatusOK, Body: dto.QuestPage{
		Quest:   *questFull,
		Tasks:   mapper.TaskToTaskFullInfoArray(quest.Tasks, req.Game.ExtID),
		Records: mapper.RecordToRecordFullArray(quest.Records, req.Game.Players, req.Game.Quests, req.Game.ExtID),
	}}
}

// FailPlayerCurrentGameQuest handles PATCH /quest/{id}/fail (protected).
func (h *QuestHandler) FailPlayerCurrentGameQuest(req httputils.RequestData[dto.NoBody]) httputils.Responder {
	quest, err := h.svc.FinishPlayerCurrentGameQuest(req.Context, req.Player, req.Game, req.Request.PathValue("ext"), false)
	if err != nil {
		return e.ErrToApiError(err)
	}

	questFull := mapper.QuestToQuestFullInfo(quest, req.Game.ExtID)

	return httputils.Response{Status: http.StatusOK, Body: dto.QuestPage{
		Quest:   *questFull,
		Tasks:   mapper.TaskToTaskFullInfoArray(quest.Tasks, req.Game.ExtID),
		Records: mapper.RecordToRecordFullArray(quest.Records, req.Game.Players, req.Game.Quests, req.Game.ExtID),
	}}
}

// ResetPlayerCurrentGameQuest handles PATCH /quest/{id}/reset (protected).
func (h *QuestHandler) ResetPlayerCurrentGameQuest(req httputils.RequestData[dto.NoBody]) httputils.Responder {
	quest, err := h.svc.ResetPlayerCurrentGameQuest(req.Context, req.Player, req.Game, req.Request.PathValue("ext"))
	if err != nil {
		return e.ErrToApiError(err)
	}

	questFull := mapper.QuestToQuestFullInfo(quest, req.Game.ExtID)

	return httputils.Response{Status: http.StatusOK, Body: dto.QuestPage{
		Quest:   *questFull,
		Tasks:   mapper.TaskToTaskFullInfoArray(quest.Tasks, req.Game.ExtID),
		Records: mapper.RecordToRecordFullArray(quest.Records, req.Game.Players, req.Game.Quests, req.Game.ExtID),
	}}
}

// UpdatePlayerCurrentGameQuestTasks handles PATCH /quest/tasks (protected).
func (h *QuestHandler) UpdatePlayerCurrentGameQuestTasks(req httputils.RequestData[dto.QuestTasksPatch]) httputils.Responder {
	questExt, err := resourceExt(req.Request.PathValue("ext"), req.Body.QuestExtID)
	if err != nil {
		return e.ErrToApiError(err)
	}

	quest, err := h.svc.GetPlayerCurrentGameQuestByExt(req.Context, req.Player, req.Game, questExt)
	if err != nil {
		return e.ErrToApiError(err)
	}

	tasks, err := h.svc.UpdatePlayerCurrentGameQuestTasks(req.Context, req.Body.Tasks, quest, req.Player.ID)
	if err != nil {
		return e.ErrToApiError(err)
	}

	tasksArrayFull := mapper.TaskToTaskFullInfoArray(tasks, req.Game.ExtID)
	return httputils.Response{Status: http.StatusOK, Body: tasksArrayFull}
}
