package service

import (
	"context"
	"database/sql"
	"errors"
	"personae-fasti/internal/domain"
	"personae-fasti/internal/dto"
	e "personae-fasti/internal/pkg/errorutils"
	"personae-fasti/internal/repo"
	gu "personae-fasti/pkg/gewi-utils"
)

type RecordService struct {
	recordRepo repo.RecordRepository
	playerRepo repo.PlayerRepository
	gameRepo   repo.GameRepository
	questRepo  repo.QuestRepository
}

func NewRecordService(playerRepo repo.PlayerRepository, gameRepo repo.GameRepository, recordRepo repo.RecordRepository, questRepo repo.QuestRepository) *RecordService {
	return &RecordService{
		recordRepo: recordRepo,
		playerRepo: playerRepo,
		gameRepo:   gameRepo,
		questRepo:  questRepo,
	}
}

// Get records in current game available for player
func (s *RecordService) GetPlayerCurrentGameRecords(ctx context.Context, player *domain.Player, game *domain.Game) ([]domain.Record, error) {
	records, err := s.recordRepo.GetCurrentGameRecordList(ctx, game.ID, player.ID)
	if err != nil {
		return nil, e.NewInternalError("Ошибка получения записей", err)
	}
	return records, nil
}

// Post record in player current game
func (s *RecordService) PostPlayerCurrentGameRecord(ctx context.Context, player *domain.Player, game *domain.Game, recordInsert *dto.RecordInsert) (*domain.Record, error) {
	quest, err := s.resolveQuest(ctx, player, game, recordInsert.QuestExtID)
	if err != nil {
		return nil, err
	}
	if quest != nil {
		recordInsert.QuestID = quest.ID
	}
	record := &domain.Record{
		Text:     recordInsert.Text,
		PlayerID: player.ID,
		GameID:   game.ID,
		QuestID:  recordInsert.QuestID,
		HiddenBy: gu.TernaryInt(recordInsert.Hidden, player.ID, 0),
	}

	record.Quest = quest
	record, err = s.recordRepo.PostRecord(ctx, record)
	if err != nil {
		return nil, e.NewInternalError("Ошибка записи", err)
	}
	return record, nil
}

// Post record in player current game
func (s *RecordService) EditPlayerCurrentGameRecord(ctx context.Context, player *domain.Player, game *domain.Game, recordUpdate *dto.RecordUpdate) (*domain.Record, error) {
	if err := s.checkRecordEditor(ctx, player, game, recordUpdate.ExtID); err != nil {
		return nil, err
	}
	quest, err := s.resolveQuest(ctx, player, game, recordUpdate.QuestExtID)
	if err != nil {
		return nil, err
	}
	if quest != nil {
		recordUpdate.QuestID = quest.ID
	}
	record, err := s.recordRepo.EditRecord(ctx, recordUpdate, player.ID, game.ID)
	if errors.Is(err, repo.ErrNotFound) {
		return nil, e.NewNotFoundError("Запись не найдена")
	}
	if err != nil {
		return nil, e.NewInternalError("Ошибка записи", err)
	}
	record.Quest = quest
	return record, nil
}

func (s *RecordService) resolveQuest(ctx context.Context, player *domain.Player, game *domain.Game, questExt string) (*domain.Quest, error) {
	if questExt == "" {
		return nil, nil
	}
	quest, err := s.questRepo.GetPlayerCurrentGameQuestByExt(ctx, game.ID, questExt)
	if err != nil {
		return nil, e.NewInternalError("Ошибка получения квеста", err)
	}
	if quest == nil {
		return nil, e.NewValidationError("quest is not in the current game")
	}
	if quest.HiddenBy != 0 && quest.HiddenBy != player.ID {
		return nil, e.NewForbiddenError("quest is hidden by another player")
	}
	return quest, nil
}

func (s *RecordService) checkRecordEditor(ctx context.Context, player *domain.Player, game *domain.Game, recordExt string) error {
	record, err := s.recordRepo.GetRecord(ctx, game.ID, recordExt)
	if errors.Is(err, sql.ErrNoRows) || errors.Is(err, repo.ErrNotFound) || (err == nil && record == nil) {
		return e.NewNotFoundError("Запись не найдена")
	}
	if err != nil {
		return e.NewInternalError("Ошибка получения записи", err)
	}
	if err := ensureHiddenContentEditable(record.HiddenBy, player.ID); err != nil {
		return err
	}
	if player.ID != record.PlayerID && player.ID != game.GMID && (game.Settings == nil || !game.Settings.AllowAllEditRecords) {
		return e.NewForbiddenError("Нет прав на изменение записи другого игрока")
	}
	return nil
}

func (s *RecordService) DeletePlayerCurrentGameRecord(ctx context.Context, player *domain.Player, game *domain.Game, recordExt string) error {
	if err := s.checkRecordEditor(ctx, player, game, recordExt); err != nil {
		return err
	}

	err := s.recordRepo.SoftDeleteRecord(ctx, game.ID, player.ID, recordExt)
	if errors.Is(err, repo.ErrNotFound) {
		return e.NewNotFoundError("Запись не найдена")
	}
	if err != nil {
		return e.NewInternalError("Ошибка удаления записи", err)
	}
	return nil
}
