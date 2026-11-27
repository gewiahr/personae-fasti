package service

import (
	"context"
	"errors"
	"fmt"
	"personae-fasti/internal/domain"
	"personae-fasti/internal/dto"
	e "personae-fasti/internal/pkg/errorutils"
	"personae-fasti/internal/repo"
)

type QuestService struct {
	repo       repo.QuestRepository
	recordRepo repo.RecordRepository
}

func NewQuestService(
	repo repo.QuestRepository,
	recordRepo repo.RecordRepository,
) *QuestService {
	return &QuestService{
		repo:       repo,
		recordRepo: recordRepo,
	}
}

func (s *QuestService) GetPlayerCurrentGameQuests(ctx context.Context, player *domain.Player, game *domain.Game) ([]domain.Quest, error) {
	quests, err := s.repo.GetCurrentGameQuestList(ctx, game.ID, player.ID)
	if err != nil {
		return nil, e.NewInternalError("Ошибка получения квестов", err)
	}
	return quests, nil
}

func (s *QuestService) GetPlayerCurrentGameQuestByID(ctx context.Context, player *domain.Player, game *domain.Game, questID int) (*domain.Quest, error) {
	quest, err := s.repo.GetPlayerCurrentGameQuestByID(ctx, game.ID, questID)
	if err != nil {
		return nil, e.NewInternalError("Ошибка получения данных квеста", err)
	} else if quest == nil {
		return nil, e.NewNotFoundError(fmt.Sprintf("no quest with id %d", questID))
	} else if quest.GameID != game.ID {
		return nil, e.NewForbiddenError(fmt.Sprintf("quest %d is not allowed to request for the game %d", quest.ID, game.ID))
	} else if err := ensureHiddenContentEditable(quest.HiddenBy, player.ID); err != nil {
		return nil, err
	}

	if len(quest.Tasks) > 0 {
		quest.Tasks, err = s.repo.FilterAllowedTasks(ctx, quest.Tasks, player.ID)
		if err != nil {
			return nil, e.NewInternalError("Ошибка получения задач квеста", err)
		}
	}

	if len(quest.Records) > 0 {
		quest.Records, err = s.recordRepo.FilterAllowedRecords(ctx, quest.Records, game.ID, player.ID)
		if err != nil {
			return nil, e.NewInternalError("Ошибка получения записей квеста", err)
		}
	}

	return quest, nil
}

func (s *QuestService) GetPlayerCurrentGameQuestByExt(ctx context.Context, player *domain.Player, game *domain.Game, questExt string) (*domain.Quest, error) {
	quest, err := s.repo.GetPlayerCurrentGameQuestByExt(ctx, game.ID, questExt)
	if err != nil {
		return nil, e.NewInternalError("Ошибка получения данных квеста", err)
	} else if quest == nil {
		return nil, e.NewNotFoundError(fmt.Sprintf("no quest with ext %s", questExt))
	} else if err := ensureHiddenContentEditable(quest.HiddenBy, player.ID); err != nil {
		return nil, err
	}
	if len(quest.Tasks) > 0 {
		quest.Tasks, err = s.repo.FilterAllowedTasks(ctx, quest.Tasks, player.ID)
		if err != nil {
			return nil, e.NewInternalError("Ошибка получения задач квеста", err)
		}
	}
	if len(quest.Records) > 0 {
		quest.Records, err = s.recordRepo.FilterAllowedRecords(ctx, quest.Records, game.ID, player.ID)
		if err != nil {
			return nil, e.NewInternalError("Ошибка получения записей квеста", err)
		}
	}
	return quest, nil
}

func (s *QuestService) PostPlayerCurrentGameQuest(ctx context.Context, player *domain.Player, game *domain.Game, questCreateData *dto.QuestCreateData) (*domain.Quest, error) {
	quest, err := s.repo.CreatePlayerCurrentGameQuest(ctx, questCreateData, player.ID, game.ID)
	if err != nil {
		return nil, e.NewInternalError("Ошибка создания квеста", err)
	} else if quest == nil {
		return nil, e.NewNotFoundError("quest not created")
	}

	return quest, nil
}

func (s *QuestService) EditPlayerCurrentGameQuest(ctx context.Context, player *domain.Player, game *domain.Game, questUpdateData *dto.QuestUpdateData) (*domain.Quest, error) {
	existing, err := s.GetPlayerCurrentGameQuestByExt(ctx, player, game, questUpdateData.Quest.ExtID)
	if err != nil {
		return nil, err
	}
	if err := validateQuestTaskEdits(questUpdateData.Tasks, existing.Tasks); err != nil {
		return nil, err
	}
	questUpdateData.Quest.ID = existing.ID

	quest, err := s.repo.EditPlayerCurrentGameQuest(ctx, questUpdateData, player.ID, game.ID)
	if err != nil {
		return nil, e.NewInternalError("Ошибка получения данных квеста", err)
	} else if quest == nil {
		return nil, e.NewNotFoundError(fmt.Sprintf("no quest with ext %s", questUpdateData.Quest.ExtID))
	}

	if len(quest.Records) > 0 {
		quest.Records, err = s.recordRepo.FilterAllowedRecords(ctx, quest.Records, game.ID, player.ID)
		if err != nil {
			return nil, e.NewInternalError("Ошибка получения записей персонажа", err)
		}
	}

	return quest, nil
}

func (s *QuestService) FinishPlayerCurrentGameQuest(ctx context.Context, player *domain.Player, game *domain.Game, questExt string, successful bool) (*domain.Quest, error) {
	existing, err := s.GetPlayerCurrentGameQuestByExt(ctx, player, game, questExt)
	if err != nil {
		return nil, err
	}
	quest, err := s.repo.FinishPlayerCurrentGameQuest(ctx, existing.ID, game.ID, player.ID, successful)
	if err != nil {
		return nil, e.NewInternalError("Ошибка получения данных квеста", err)
	}
	/* TODO: add Tasks and Records on demand */
	return quest, nil
}

func (s *QuestService) ResetPlayerCurrentGameQuest(ctx context.Context, player *domain.Player, game *domain.Game, questExt string) (*domain.Quest, error) {
	existing, err := s.GetPlayerCurrentGameQuestByExt(ctx, player, game, questExt)
	if err != nil {
		return nil, err
	}
	quest, err := s.repo.ResetPlayerCurrentGameQuest(ctx, existing.ID, game.ID, player.ID)
	if err != nil {
		return nil, e.NewInternalError("Ошибка получения данных квеста", err)
	}
	/* TODO: add Tasks and Records on demand */
	return quest, nil
}

func (s *QuestService) GetPlayerCurrentGameQuestTasks(ctx context.Context, quest *domain.Quest) ([]domain.QuestTask, error) {
	tasks, err := s.repo.GetTasksByQuest(ctx, quest)
	if err != nil {
		return nil, e.NewInternalError("Ошибка получения задач квеста", err)
	}
	return tasks, nil
}

func validateQuestTaskEdits(updates []dto.TaskUpdate, editable []domain.QuestTask) error {
	editableIDs := make(map[int]struct{}, len(editable))
	for _, task := range editable {
		editableIDs[task.ID] = struct{}{}
	}

	seen := make(map[int]struct{}, len(updates))
	for _, task := range updates {
		if task.ID == 0 {
			continue
		}
		if _, duplicate := seen[task.ID]; duplicate {
			return e.NewValidationError(fmt.Sprintf("duplicate quest task id %d", task.ID))
		}
		seen[task.ID] = struct{}{}
		if _, allowed := editableIDs[task.ID]; !allowed {
			return e.NewForbiddenError("quest task is not editable by this player")
		}
	}

	return nil
}

func (s *QuestService) UpdatePlayerCurrentGameQuestTasks(ctx context.Context, tasksPatch []dto.TaskPatch, quest *domain.Quest, playerID int) ([]domain.QuestTask, error) {
	tasks, err := s.repo.UpdateTasks(ctx, tasksPatch, quest, playerID)
	if errors.Is(err, repo.ErrNotFound) {
		return nil, e.NewNotFoundError("Задача не найдена в квесте")
	}
	if err != nil {
		return nil, e.NewInternalError("Ошибка обновления данных задач квеста", err)
	}
	return tasks, nil
}
