package service

import (
	"context"
	"personae-fasti/internal/domain"
	e "personae-fasti/internal/pkg/errorutils"
	"personae-fasti/internal/repo"
)

type PlayerService struct {
	playerRepo repo.PlayerRepository
	gameRepo   repo.GameRepository
}

func NewPlayerService(playerRepo repo.PlayerRepository, gameRepo repo.GameRepository) *PlayerService {
	return &PlayerService{
		playerRepo: playerRepo,
		gameRepo:   gameRepo,
	}
}

func (s *PlayerService) GetPlayerSettings(ctx context.Context, player *domain.Player) (*domain.Player, error) {
	p, err := s.playerRepo.GetPlayerWithGames(ctx, player.ID)
	if err != nil {
		return nil, e.NewInternalError("Ошибка получения данных игрока", err)
	}

	return p, nil
}

func (s *PlayerService) GetPersonalNote(ctx context.Context, player *domain.Player) (string, error) {
	note, err := s.playerRepo.GetPersonalNote(ctx, player.ID)
	if err != nil {
		return "", e.NewInternalError("Ошибка получения личных заметок", err)
	}
	return note, nil
}

func (s *PlayerService) UpdatePersonalNote(ctx context.Context, player *domain.Player, note string) (string, error) {
	updatedNote, err := s.playerRepo.UpdatePersonalNote(ctx, player.ID, note)
	if err != nil {
		return "", e.NewInternalError("Ошибка сохранения личных заметок", err)
	}
	return updatedNote, nil
}

func (s *PlayerService) GetPlayerInvites(ctx context.Context, player *domain.Player) ([]domain.GameInvite, error) {
	invites, err := s.gameRepo.GetPlayerInvites(ctx, player.ID)
	if err != nil {
		return nil, e.NewInternalError("Ошибка получения данных игрока", err)
	}

	return invites, nil
}

func (s *PlayerService) AcceptGameInvite(ctx context.Context, player *domain.Player, inviteCode string) error {
	invite, err := s.playerRepo.GetInvite(ctx, player.ID, inviteCode)
	if err != nil {
		return e.NewInternalError("unable to get invite", err)
	}
	if invite == nil {
		return e.NewNotFoundError("invite does not exist")
	}

	if err := s.playerRepo.AddPlayerToGame(ctx, invite.PlayerID, invite.GameID); err != nil {
		return e.NewInternalError("cannot add player to game", err)
	}

	return nil
}

func (s *PlayerService) RefuseGameInvite(ctx context.Context, player *domain.Player, inviteCode string) error {
	invite, err := s.playerRepo.GetInvite(ctx, player.ID, inviteCode)
	if err != nil {
		return e.NewInternalError("unable to get invite", err)
	}
	if invite == nil {
		return e.NewNotFoundError("invite does not exist")
	}

	if err := s.gameRepo.DeleteInvite(ctx, invite); err != nil {
		return e.NewInternalError("unable to delete invite", err)
	}

	return nil
}
