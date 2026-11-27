package bunrepo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"personae-fasti/internal/domain"
	"personae-fasti/internal/dto"
	"personae-fasti/internal/repo"
	"time"

	"github.com/uptrace/bun"
)

var _ repo.GameRepository = (*GameRepo)(nil)

type GameRepo struct {
	db *bun.DB
}

func NewGameRepo(db *bun.DB) *GameRepo {
	return &GameRepo{db: db}
}

func (r *GameRepo) FindPlayerGame(ctx context.Context, playerID int, gameExt string, includeDetails bool) (*domain.Game, error) {
	game := new(domain.Game)
	query := r.db.NewSelect().Model(game).
		Where("game.ext = ? AND game.deleted IS NULL", gameExt).
		Where("EXISTS (SELECT 1 FROM players_games WHERE game_id = game.id AND player_id = ?)", playerID).
		Relation("Players").Relation("Settings").Relation("Quests", func(query *bun.SelectQuery) *bun.SelectQuery {
			return query.Where("quest.deleted IS NULL AND (quest.hidden_by = 0 OR quest.hidden_by = ?)", playerID)
		})
	if includeDetails {
		query.Relation("GM").Relation("Sessions").Relation("Invites")
	}
	if err := query.Scan(ctx); errors.Is(err, sql.ErrNoRows) {
		return nil, repo.ErrNotFound
	} else if err != nil {
		return nil, err
	}
	return game, nil
}

func (r *GameRepo) FindResourceGame(ctx context.Context, playerID int, resourceType, resourceExt string) (*domain.Game, error) {
	game := new(domain.Game)
	if err := r.db.NewSelect().Model(game).ColumnExpr("game.ext, game.name").
		Join("JOIN ? AS resource ON resource.game_id = game.id", bun.Ident(resourceType)).
		Where("game.deleted IS NULL AND resource.ext = ? AND resource.deleted IS NULL", resourceExt).
		Where("(resource.hidden_by = 0 OR resource.hidden_by = ?)", playerID).
		Where("EXISTS (SELECT 1 FROM players_games WHERE game_id = game.id AND player_id = ?)", playerID).
		Scan(ctx); errors.Is(err, sql.ErrNoRows) {
		return nil, repo.ErrNotFound
	} else if err != nil {
		return nil, err
	}
	return game, nil
}

func (r *GameRepo) GetCurrentGame(ctx context.Context, playerCurrentGameID int) (*domain.Game, error) {
	game := new(domain.Game)
	err := r.db.NewSelect().
		Model(game).
		Where("game.id = ?", playerCurrentGameID).
		Relation("GM").
		Relation("Players").
		Relation("Sessions").
		Relation("Settings").
		Relation("Invites").
		Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, repo.ErrNotFound
	}
	return game, err
}

func (r *GameRepo) GetByExt(ctx context.Context, gameExt string) (*domain.Game, error) {
	game := new(domain.Game)
	err := r.db.NewSelect().
		Model(game).
		Where("game.ext = ?", gameExt).
		Relation("GM").
		Relation("Players").
		Relation("Sessions").
		Relation("Settings").
		Relation("Invites").
		Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, repo.ErrNotFound
	}
	return game, err
}

func (r *GameRepo) Create(ctx context.Context, game *domain.Game, creatorID int) (*domain.Game, error) {
	err := r.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.NewInsert().Model(game).Returning("*").Exec(ctx); err != nil {
			return err
		}
		if _, err := tx.NewInsert().Model(&domain.GameSettings{GameID: game.ID}).Exec(ctx); err != nil {
			return err
		}
		if _, err := tx.NewInsert().Model(&domain.PlayerGame{PlayerID: creatorID, GameID: game.ID}).Exec(ctx); err != nil {
			return err
		}
		if _, err := tx.NewInsert().Model(&domain.GameImageQuota{GameID: game.ID}).Exec(ctx); err != nil {
			return err
		}
		return tx.NewSelect().
			Model(game).
			Where("game.id = ?", game.ID).
			Relation("GM").
			Relation("Players").
			Relation("Sessions").
			Relation("Settings").
			Relation("Invites").
			Scan(ctx)
	})
	return game, err
}

func (r *GameRepo) UpdateByExt(ctx context.Context, game *domain.Game) (*domain.Game, error) {
	_, err := r.db.NewUpdate().
		Model(game).
		Where("ext = ? AND deleted IS NULL", game.ExtID).
		Set("name = ?", game.Name).
		Returning("*").
		Exec(ctx)
	return game, err
}

func (r *GameRepo) GetCurrentGameSession(ctx context.Context, gameID int) (*domain.Session, error) {
	var currentSession domain.Session

	if err := r.db.NewSelect().Model(&currentSession).Where("game_id = ? AND end_time IS NULL", gameID).Scan(context.Background()); err == sql.ErrNoRows {
		return nil, nil
	} else if err != nil {
		return nil, err
	}

	return &currentSession, nil
}

func (r *GameRepo) GetGameSessionByNumber(ctx context.Context, gameID int, sessionNumber int) (*domain.Session, error) {
	var currentSession domain.Session

	if err := r.db.NewSelect().Model(&currentSession).Where("game_id = ? AND number = ?", gameID, sessionNumber).Scan(context.Background()); err == sql.ErrNoRows {
		return nil, nil
	} else if err != nil {
		return nil, err
	}

	return &currentSession, nil
}

func (r *GameRepo) CreateNewSession(ctx context.Context, game *domain.Game) (*domain.Session, error) {
	var newSession *domain.Session
	currentSession, err := r.GetCurrentGameSession(ctx, game.ID)
	if err != nil {
		return nil, err
	}

	err = r.db.RunInTx(context.Background(), &sql.TxOptions{}, func(ctx context.Context, tx bun.Tx) error {
		sessionNumber := 0
		currentTime := time.Now().UTC()

		// Start new session
		if currentSession != nil {
			currentSession.EndTime = &currentTime

			if _, err := tx.NewUpdate().Model(currentSession).Column("end_time").WherePK().Exec(context.Background()); err == sql.ErrNoRows {
				return fmt.Errorf("cannot update previous session row")
			} else if err != nil {
				return err
			}

			sessionNumber = currentSession.Number + 1

			// Start first session
		} else {
			sessionZero := &domain.Session{
				GameID:  game.ID,
				Number:  sessionNumber,
				EndTime: &currentTime,
			}

			_, err = tx.NewInsert().Model(sessionZero).Exec(context.Background())
			if err != nil {
				return err
			}

			sessionNumber++
		}

		newSession = &domain.Session{
			GameID: game.ID,
			Number: sessionNumber,
		}

		if _, err = tx.NewInsert().Model(newSession).Exec(context.Background()); err == sql.ErrNoRows {
			return fmt.Errorf("cannot create new session row")
		} else if err != nil {
			return err
		}

		return nil
	})

	return newSession, nil
}

func (r *GameRepo) EditSession(ctx context.Context, game *domain.Game, sessionUpdate *dto.SessionUpdate) (*domain.Session, error) {
	session := new(domain.Session)
	err := r.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		err := tx.NewSelect().Model(session).
			Where("game_id = ? AND number = ?", game.ID, sessionUpdate.Number).
			For("UPDATE").Scan(ctx)
		if errors.Is(err, sql.ErrNoRows) {
			return repo.ErrNotFound
		}
		if err != nil {
			return err
		}

		session.Name = sessionUpdate.Name
		if _, err := tx.NewUpdate().Model(session).Column("name").
			WherePK().Where("game_id = ?", game.ID).Exec(ctx); err != nil {
			return err
		}

		if session.Number > 0 {
			result, err := tx.NewUpdate().Model((*domain.Session)(nil)).
				Set("end_time = ?", sessionUpdate.StartTime).
				Where("game_id = ? AND number = ?", game.ID, session.Number-1).
				Exec(ctx)
			if err != nil {
				return err
			}
			rows, err := result.RowsAffected()
			if err != nil {
				return err
			}
			if rows == 0 {
				return repo.ErrNotFound
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return session, nil
}

func (r *GameRepo) RemoveLastSession(ctx context.Context, game *domain.Game) error {
	currentSession, err := r.GetCurrentGameSession(ctx, game.ID)
	if err != nil {
		return err
	}
	if currentSession == nil {
		return nil
	}

	// TOOD: refactorty to make correct state machine and error return
	if err := r.db.RunInTx(ctx, &sql.TxOptions{}, func(ctx context.Context, tx bun.Tx) error {
		var previousSession domain.Session
		if currentSession.Number > 0 {
			if err := tx.NewSelect().Model(&previousSession).Where("game_id = ? AND number = ?", game.ID, currentSession.Number-1).Scan(ctx, &previousSession); err != nil {
				return err
			}
			if _, err := tx.NewUpdate().Model((*domain.Session)(nil)).Set("end_time = NULL").Where("id = ?", previousSession.ID).Returning("*").Exec(ctx, &previousSession); err != nil {
				return err
			}
			if _, err := tx.NewDelete().Model(currentSession).WherePK().Returning("*").Exec(ctx, currentSession); err != nil {
				return err
			}
		}

		return nil

	}); err != nil {
		return err
	}

	return nil
}

func (r *GameRepo) GetPlayerInvites(ctx context.Context, playerID int) ([]domain.GameInvite, error) {
	var invites []domain.GameInvite

	_, err := r.db.NewSelect().
		Model(&invites).
		Where("player_id = ?", playerID).
		Relation("Player").
		Relation("Game").
		Relation("InvitedBy").
		Exec(context.Background(), &invites)

	if err == sql.ErrNoRows {
		return nil, nil
	} else if err != nil {
		return nil, err
	}

	return invites, nil
}

func (r *GameRepo) GetGameInvites(ctx context.Context, gameID int) ([]domain.GameInvite, error) {
	var invites []domain.GameInvite

	_, err := r.db.NewSelect().
		Model(&invites).
		Where("game_id = ?", gameID).
		Relation("Player").
		Relation("Game").
		Relation("InvitedBy").
		Exec(context.Background(), &invites)

	if err == sql.ErrNoRows {
		return nil, nil
	} else if err != nil {
		return nil, err
	}

	return invites, nil
}

func (r *GameRepo) InvitePlayer(ctx context.Context, invite *domain.GameInvite) error {
	if _, err := r.db.NewInsert().Model(invite).Exec(context.Background(), invite); err != nil {
		return err
	}

	return nil
}

func (r *GameRepo) DeleteInvite(ctx context.Context, invite *domain.GameInvite) error {
	if _, err := r.db.NewDelete().Model(invite).WherePK().Exec(context.Background()); err == sql.ErrNoRows {
		return err
	} else if err != nil {
		return err
	}

	return nil
}

func (r *GameRepo) UpdateGameSettings(ctx context.Context, gameID int, settingsUpdate *dto.GameSettingsUpdate) (*domain.GameSettings, error) {
	gameSettings := &domain.GameSettings{
		GameID:              gameID,
		AllowAllEditRecords: settingsUpdate.AllowAllEditRecords,
	}

	_, err := r.db.NewUpdate().Model(gameSettings).Column("allow_all_edit_records").WherePK().Returning("*").Exec(ctx)
	if err != nil {
		return nil, err
	}

	return gameSettings, nil
}
