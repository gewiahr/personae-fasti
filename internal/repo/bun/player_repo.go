package bunrepo

import (
	"context"
	"database/sql"
	"errors"
	"personae-fasti/internal/domain"
	e "personae-fasti/internal/pkg/errorutils"
	"personae-fasti/internal/repo"
	"time"

	"github.com/uptrace/bun"
)

var _ repo.PlayerRepository = (*PlayerRepo)(nil)

type PlayerRepo struct {
	db *bun.DB
}

func NewPlayerRepo(db *bun.DB) *PlayerRepo { return &PlayerRepo{db: db} }

func (r *PlayerRepo) GetByID(ctx context.Context, id int) (*domain.Player, error) {
	player := &domain.Player{ID: id}
	err := r.db.NewSelect().
		Model(player).
		WherePK().
		Relation("RegData").
		Scan(ctx)
	if err == sql.ErrNoRows {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	return player, nil
}

// TODO: verify the player's deletion status during authentication.
func (r *PlayerRepo) GetByToken(ctx context.Context, tokenHash string) (*domain.Player, error) {
	token := new(domain.Token)
	err := r.db.NewSelect().Model(token).Where("token_hash = ?", tokenHash).
		Where("revoked = ?", false).
		Where("expires_at > CURRENT_TIMESTAMP").
		Where("(token.session_id IS NULL OR EXISTS (SELECT 1 FROM auth_session AS s WHERE s.id = token.session_id AND NOT s.revoked AND s.expires_at > CURRENT_TIMESTAMP))").
		Relation("Player").Relation("Player.RegData").Scan(ctx)
	if err == sql.ErrNoRows {
		if _, updateErr := r.db.NewUpdate().Model((*domain.Token)(nil)).
			Set("revoked = ?", true).
			Where("token_hash = ? AND revoked IS DISTINCT FROM TRUE AND expires_at <= CURRENT_TIMESTAMP", tokenHash).
			Exec(ctx); updateErr != nil {
			return nil, updateErr
		}
		return nil, e.NewNotFoundError("")
	} else if err != nil {
		return nil, err
	}
	if token.Player == nil {
		return nil, e.NewNotFoundError("")
	}
	return token.Player, nil
}

func (r *PlayerRepo) CreateAuthSession(ctx context.Context, session *domain.AuthSession, refresh *domain.RefreshToken, access *domain.Token) error {
	return r.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.NewInsert().Model(session).Returning("id").Exec(ctx); err != nil {
			return err
		}
		refresh.SessionID = session.ID
		access.SessionID = &session.ID
		if _, err := tx.NewInsert().Model(refresh).Exec(ctx); err != nil {
			return err
		}
		_, err := tx.NewInsert().Model(access).Exec(ctx)
		return err
	})
}

func (r *PlayerRepo) RotateRefreshToken(ctx context.Context, oldHash string, next *domain.RefreshToken, access *domain.Token) (*domain.Player, string, time.Time, error) {
	var player *domain.Player
	var expiresAt time.Time
	var sessionExt string
	var rejected bool
	err := r.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		var session domain.AuthSession
		var usedAt sql.NullTime
		var unexpired bool
		row := tx.QueryRowContext(ctx, `SELECT s.id, s.ext, s.player_id, s.expires_at, s.revoked, r.used_at, s.expires_at > CURRENT_TIMESTAMP FROM refresh_token r JOIN auth_session s ON s.id = r.session_id WHERE r.token_hash = ? FOR UPDATE OF s`, oldHash)
		if err := row.Scan(&session.ID, &session.ExtID, &session.PlayerID, &session.ExpiresAt, &session.Revoked, &usedAt, &unexpired); errors.Is(err, sql.ErrNoRows) {
			rejected = true
			return nil
		} else if err != nil {
			return err
		}
		if usedAt.Valid {
			_, err := tx.NewUpdate().Model(&session).Set("revoked = true").WherePK().Exec(ctx)
			rejected = true
			return err
		}
		if session.Revoked || !unexpired {
			rejected = true
			return nil
		}
		expiresAt = session.ExpiresAt
		sessionExt = session.ExtID
		updated, err := tx.NewUpdate().Model((*domain.RefreshToken)(nil)).Set("used_at = CURRENT_TIMESTAMP").Where("token_hash = ? AND used_at IS NULL", oldHash).Exec(ctx)
		if err != nil {
			return err
		}
		count, err := updated.RowsAffected()
		if err != nil {
			return err
		}
		if count != 1 {
			_, err := tx.NewUpdate().Model(&session).Set("revoked = true").WherePK().Exec(ctx)
			rejected = true
			return err
		}
		next.SessionID = session.ID
		access.SessionID = &session.ID
		access.PlayerID = session.PlayerID
		if _, err := tx.NewInsert().Model(next).Exec(ctx); err != nil {
			return err
		}
		if _, err := tx.NewInsert().Model(access).Exec(ctx); err != nil {
			return err
		}
		player = &domain.Player{ID: session.PlayerID}
		return tx.NewSelect().Model(player).WherePK().Relation("RegData").Scan(ctx)
	})
	if err != nil {
		return nil, "", time.Time{}, err
	}
	if rejected {
		return nil, "", time.Time{}, e.NewNotFoundError("")
	}
	return player, sessionExt, expiresAt, nil
}

func (r *PlayerRepo) RevokeRefreshSession(ctx context.Context, refreshHash, accessHash string) (bool, error) {
	result, err := r.db.ExecContext(ctx, `UPDATE auth_session SET revoked = true WHERE id IN (SELECT session_id FROM refresh_token WHERE token_hash = ?) AND id IN (SELECT session_id FROM tokens WHERE token_hash = ?)`, refreshHash, accessHash)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count > 0, err
}

func (r *PlayerRepo) RevokeAccessSession(ctx context.Context, tokenHash string) error {
	return r.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE auth_session SET revoked = true WHERE id IN (SELECT session_id FROM tokens WHERE token_hash = ? AND revoked = false AND expires_at > CURRENT_TIMESTAMP)`, tokenHash); err != nil {
			return err
		}
		_, err := tx.NewUpdate().Model((*domain.Token)(nil)).Set("revoked = true").Where("token_hash = ? AND revoked = false AND expires_at > CURRENT_TIMESTAMP", tokenHash).Exec(ctx)
		return err
	})
}

func (r *PlayerRepo) RevokeToken(ctx context.Context, playerID int, tokenHash string) error {
	_, err := r.db.NewUpdate().Model((*domain.Token)(nil)).
		Set("revoked = ?", true).
		Where("player_id = ? AND token_hash = ?", playerID, tokenHash).
		Exec(ctx)
	return err
}

func (r *PlayerRepo) GetByUsername(ctx context.Context, username string) (*domain.Player, error) {
	player := &domain.Player{}
	err := r.db.NewSelect().
		Model(player).
		Where("LOWER(username) = LOWER(?)", username).
		Relation("RegData").
		Scan(ctx)
	if err == sql.ErrNoRows {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	return player, nil
}

func (r *PlayerRepo) CreatePlayer(ctx context.Context, player *domain.Player) (*domain.Player, error) {
	if err := r.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.NewInsert().Model(player).Returning("*").Exec(ctx); err != nil {
			return err
		}

		playerRegData := &domain.PlayerRegData{
			PlayerID:    player.ID,
			UsernameSet: true,
		}
		if _, err := tx.NewInsert().Model(playerRegData).Returning("*").Exec(ctx); err != nil {
			return err
		}

		player.RegData = playerRegData

		return nil
	}); err != nil {
		return nil, err
	}

	return player, nil
}

func (r *PlayerRepo) IsUsernameFree(ctx context.Context, username string) (bool, error) {
	count, err := r.db.NewSelect().
		Model(&domain.Player{}).
		Where("LOWER(username) = LOWER(?)", username).
		Count(ctx)
	if err != nil {
		return false, err
	}

	return count == 0, nil
}

func (r *PlayerRepo) InsertToken(ctx context.Context, token *domain.Token) (*domain.Token, error) {
	if _, err := r.db.NewInsert().Model(token).Returning("*").Exec(context.Background(), token); err != nil {
		return nil, err
	}
	return token, nil
}

func (s *PlayerRepo) SetPlayerPassword(ctx context.Context, playerID int, passwordHash string) (*domain.Player, error) {
	player := &domain.Player{ID: playerID}
	if _, err := s.db.NewUpdate().Model(player).WherePK().Set("password_hash = ?", passwordHash).Returning("*").Exec(ctx); err != nil {
		return nil, err
	}
	return player, nil
}

func (r *PlayerRepo) GetPlayerWithGames(ctx context.Context, playerID int) (*domain.Player, error) {
	player := &domain.Player{ID: playerID}
	err := r.db.NewSelect().
		Model(player).
		WherePK().
		Relation("Games", func(query *bun.SelectQuery) *bun.SelectQuery {
			return query.Where("game.deleted IS NULL")
		}).
		Relation("Games.GM").
		Relation("Invites.GM").
		Scan(ctx)
	if err != nil {
		return nil, err
	}
	return player, nil
}

func (r *PlayerRepo) GetPersonalNote(ctx context.Context, playerID int) (string, error) {
	var note string
	err := r.db.NewSelect().
		Model((*domain.Player)(nil)).
		Column("personal_note").
		Where("id = ?", playerID).
		Scan(ctx, &note)
	if err != nil {
		return "", err
	}
	return note, nil
}

func (r *PlayerRepo) UpdatePersonalNote(ctx context.Context, playerID int, note string) (string, error) {
	player := &domain.Player{ID: playerID}
	_, err := r.db.NewUpdate().
		Model(player).
		WherePK().
		Set("personal_note = ?", note).
		Returning("personal_note").
		Exec(ctx, player)
	if err != nil {
		return "", err
	}
	return player.PersonalNote, nil
}

//GetInviteByExt

func (r *PlayerRepo) GetInvite(ctx context.Context, playerID int, inviteCode string) (*domain.GameInvite, error) {
	invite := &domain.GameInvite{
		PlayerID: playerID,
	}
	err := r.db.NewSelect().
		Model(invite).
		Where("player_id = ? AND code = ?", playerID, inviteCode).
		Scan(context.Background(), invite)
	if err == sql.ErrNoRows {
		return nil, nil
	} else if err != nil {
		return nil, err
	}

	return invite, nil
}

func (r *PlayerRepo) AddPlayerToGame(ctx context.Context, playerID, gameID int) error {
	if err := r.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		newPlayerGame := domain.PlayerGame{
			PlayerID: playerID,
			GameID:   gameID,
		}
		if _, err := tx.NewInsert().Model(&newPlayerGame).Returning("*").Exec(ctx, &newPlayerGame); err != nil {
			return err
		}

		gameInvite := domain.GameInvite{
			PlayerID: playerID,
			GameID:   gameID,
		}
		if _, err := tx.NewDelete().Model(&gameInvite).WherePK().Exec(ctx); err != nil {
			return err
		}

		return nil
	}); err != nil {
		return err
	}

	return nil
}
