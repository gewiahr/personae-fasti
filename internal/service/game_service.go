package service

import (
	"context"
	"errors"
	"personae-fasti/internal/domain"
	"personae-fasti/internal/dto"
	e "personae-fasti/internal/pkg/errorutils"
	"personae-fasti/internal/repo"
)

type GameService struct {
	recordRepo repo.RecordRepository
	playerRepo repo.PlayerRepository
	gameRepo   repo.GameRepository
}

func NewGameService(playerRepo repo.PlayerRepository, gameRepo repo.GameRepository, recordRepo repo.RecordRepository) *GameService {
	return &GameService{
		recordRepo: recordRepo,
		playerRepo: playerRepo,
		gameRepo:   gameRepo,
	}
}

func (s *GameService) GetPlayerGameByExt(ctx context.Context, playerID int, gameExt string) (*domain.Game, error) {
	return s.findPlayerGame(ctx, playerID, gameExt, true)
}

func (s *GameService) ResolveGame(ctx context.Context, playerID int, gameExt string) (*domain.Game, error) {
	return s.findPlayerGame(ctx, playerID, gameExt, false)
}

func (s *GameService) findPlayerGame(ctx context.Context, playerID int, gameExt string, includeDetails bool) (*domain.Game, error) {
	if gameExt == "" {
		return nil, e.NewNotFoundError("Игра не найдена")
	}
	game, err := s.gameRepo.FindPlayerGame(ctx, playerID, gameExt, includeDetails)
	if errors.Is(err, repo.ErrNotFound) {
		return nil, e.NewNotFoundError("Игра не найдена")
	}
	if err != nil {
		return nil, e.NewInternalError("Ошибка получения данных игры", err)
	}
	return game, nil
}

func (s *GameService) FindResourceGame(ctx context.Context, playerID int, resourceType, resourceExt string) (*domain.Game, error) {
	switch resourceType {
	case "char", "npc", "location", "quest":
	default:
		return nil, e.NewValidationError("Неизвестный тип сущности")
	}
	if resourceExt == "" {
		return nil, e.NewValidationError("Идентификатор сущности обязателен")
	}
	game, err := s.gameRepo.FindResourceGame(ctx, playerID, resourceType, resourceExt)
	if errors.Is(err, repo.ErrNotFound) {
		return nil, e.NewNotFoundError("Сущность не найдена")
	}
	if err != nil {
		return nil, e.NewInternalError("Ошибка поиска игры", err)
	}
	return game, nil
}

func (s *GameService) CreateGame(ctx context.Context, player *domain.Player, title string) (*domain.Game, error) {
	newGame := &domain.Game{
		Name: title,
		GMID: player.ID,
	}

	if valid, message := newGame.ValidateGameTitle(); !valid {
		return nil, e.NewValidationError(message)
	}

	game, err := s.gameRepo.Create(ctx, newGame, player.ID)
	if err != nil {
		return nil, e.NewInternalError("Невозможно создать новую игру", err)
	}

	return game, nil
}

func (s *GameService) EditGame(ctx context.Context, player *domain.Player, game *domain.Game, gameEdit *dto.GameUpdate) (*domain.Game, error) {
	if game.GMID != player.ID {
		return nil, e.NewForbiddenError("Только мастер может изменять игру")
	}
	updated := &domain.Game{
		Name:  gameEdit.Title,
		ExtID: game.ExtID,
	}

	if valid, message := updated.ValidateGameTitle(); !valid {
		return nil, e.NewValidationError(message)
	}

	if _, err := s.gameRepo.UpdateByExt(ctx, updated); err != nil {
		return nil, e.NewInternalError("Невозможно обновить игру", err)
	}

	return s.GetPlayerGameByExt(ctx, player.ID, game.ExtID)
}

func (s *GameService) StartNewGameSession(ctx context.Context, player *domain.Player, game *domain.Game) (*domain.Session, error) {
	if game.GMID != player.ID {
		return nil, e.NewForbiddenError("only GM may start new session")
	}

	newSession, err := s.gameRepo.CreateNewSession(ctx, game)
	if err != nil {
		return nil, e.NewInternalError("fail to create new session", err)
	}

	return newSession, nil
}

func (s *GameService) EditGameSession(ctx context.Context, player *domain.Player, game *domain.Game, sessionUpdate *dto.SessionUpdate) (*domain.Session, error) {
	if game.GMID != player.ID {
		return nil, e.NewForbiddenError("only GM may edit session")
	}

	session := &domain.Session{
		Name: sessionUpdate.Name,
	}

	if valid, message := session.ValidateSessionTitle(); !valid {
		return nil, e.NewValidationError(message)
	}

	if sessionUpdate.Number > 0 && sessionUpdate.StartTime.IsZero() {
		return nil, e.NewValidationError("Укажите начало сессии")
	}

	updatedSession, err := s.gameRepo.EditSession(ctx, game, sessionUpdate)
	if errors.Is(err, repo.ErrNotFound) {
		return nil, e.NewNotFoundError("Сессия не найдена")
	}
	if err != nil {
		return nil, e.NewInternalError("Невозможно обновить сессию", err)
	}

	return updatedSession, nil
}

func (s *GameService) RemoveLastGameSession(ctx context.Context, player *domain.Player, game *domain.Game) error {
	if game.GMID != player.ID {
		return e.NewForbiddenError("only GM may delete session")
	}

	err := s.gameRepo.RemoveLastSession(ctx, game)
	if err != nil {
		return e.NewInternalError("Невозможно удалить сессию", err)
	}

	return nil
}

func (s *GameService) InvitePlayer(ctx context.Context, player *domain.Player, game *domain.Game, invited string) error {
	if game.GMID != player.ID {
		return e.NewForbiddenError("only GM may invite players")
	}

	playerInvited, err := s.playerRepo.GetByUsername(ctx, invited)
	if err != nil {
		return e.NewInternalError("error getting players", err)
	}
	if playerInvited == nil {
		return e.NewNotFoundError("Нет игрока с таким именем")
	}

	details, err := s.gameRepo.GetCurrentGame(ctx, game.ID)
	if err != nil {
		return e.NewInternalError("error getting current game", err)
	}

	for _, inv := range details.Invites {
		if inv.ID == playerInvited.ID {
			return e.NewValidationError("Игрок уже приглашён")
		}
	}

	for _, pl := range details.Players {
		if pl.ID == playerInvited.ID {
			return e.NewValidationError("Игрок уже участвует в игре")
		}
	}

	err = s.gameRepo.InvitePlayer(ctx, &domain.GameInvite{
		GameID:      game.ID,
		PlayerID:    playerInvited.ID,
		InvitedByID: player.ID,
	})
	if err != nil {
		return e.NewInternalError("error inviting player", err)
	}

	return nil
}

func (s *GameService) RemoveInvite(ctx context.Context, player *domain.Player, game *domain.Game, invited string) error {
	if game.GMID != player.ID {
		return e.NewForbiddenError("only GM may delete invites")
	}

	playerInvited, err := s.playerRepo.GetByUsername(ctx, invited)
	if err != nil {
		return e.NewInternalError("error getting players", err)
	}
	if playerInvited == nil {
		return e.NewNotFoundError("no player with such username")
	}

	err = s.gameRepo.DeleteInvite(ctx, &domain.GameInvite{GameID: game.ID, PlayerID: playerInvited.ID})
	if err != nil {
		return e.NewInternalError("error removing invite", err)
	}

	return nil
}

func (s *GameService) UpdateGameSettings(ctx context.Context, player *domain.Player, game *domain.Game, settingsUpdate *dto.GameSettingsUpdate) (*domain.Game, error) {
	if game.GMID != player.ID {
		return nil, e.NewForbiddenError("Только мастер может изменять настройки игры")
	}
	if _, err := s.gameRepo.UpdateGameSettings(ctx, game.ID, settingsUpdate); err != nil {
		return nil, e.NewInternalError("error updating settings", err)
	}

	return s.GetPlayerGameByExt(ctx, player.ID, game.ExtID)
}
