package bunrepo

import (
	"context"
	"database/sql"
	"personae-fasti/internal/domain"
	"personae-fasti/internal/dto"
	"personae-fasti/internal/repo"
	gewiutils "personae-fasti/pkg/gewi-utils"

	"github.com/uptrace/bun"
)

var _ repo.EntitiesRepository = (*EntitiesRepo)(nil)

type EntitiesRepo struct {
	db *bun.DB
}

func NewEntitiesRepo(db *bun.DB) *EntitiesRepo {
	return &EntitiesRepo{db: db}
}

func (r *EntitiesRepo) GetCurrentGameCharList(ctx context.Context, gameID, playerID int) ([]domain.Char, error) {
	charList := []domain.Char{}
	err := r.db.NewSelect().
		Model(&charList).
		Where("game_id = ? AND deleted IS NULL AND (hidden_by = 0 OR hidden_by = ?)", gameID, playerID).
		Scan(ctx)
	if err != nil && err != sql.ErrNoRows {
		return nil, err
	}

	return charList, nil
}

func (r *EntitiesRepo) GetCurrentGameNPCList(ctx context.Context, gameID, playerID int) ([]domain.NPC, error) {
	npcList := []domain.NPC{}
	err := r.db.NewSelect().
		Model(&npcList).
		Where("game_id = ? AND deleted IS NULL AND (hidden_by = 0 OR hidden_by = ?)", gameID, playerID).
		Scan(ctx)
	if err != nil && err != sql.ErrNoRows {
		return nil, err
	}

	return npcList, nil
}

func (r *EntitiesRepo) GetCurrentGameLocationList(ctx context.Context, gameID, playerID int) ([]domain.Location, error) {
	locationList := []domain.Location{}
	err := r.db.NewSelect().
		Model(&locationList).
		Where("game_id = ? AND deleted IS NULL AND (hidden_by = 0 OR hidden_by = ?)", gameID, playerID).
		Scan(ctx)
	if err != nil && err != sql.ErrNoRows {
		return nil, err
	}

	return locationList, nil
}

func (r *EntitiesRepo) GetCurrentGameCharByID(ctx context.Context, gameID, charID int) (*domain.Char, error) {
	char := domain.Char{}
	err := r.db.NewSelect().
		Model(&char).
		Where("\"char\".id = ? AND \"char\".game_id = ? AND \"char\".deleted IS NULL", charID, gameID).
		Relation("Records").
		Relation("Records.Quest").
		Scan(ctx)
	if err == sql.ErrNoRows {
		return nil, nil
	} else if err != nil {
		return nil, err
	}

	return &char, nil
}

func (r *EntitiesRepo) GetCurrentGameNPCByID(ctx context.Context, gameID, npcID int) (*domain.NPC, error) {
	npc := domain.NPC{}
	err := r.db.NewSelect().
		Model(&npc).
		Where("\"npc\".id = ? AND \"npc\".game_id = ? AND \"npc\".deleted IS NULL", npcID, gameID).
		Relation("Records").
		Relation("Records.Quest").
		Scan(ctx)
	if err == sql.ErrNoRows {
		return nil, nil
	} else if err != nil {
		return nil, err
	}

	return &npc, nil
}

func (r *EntitiesRepo) GetCurrentGameLocationByID(ctx context.Context, gameID, locationID int) (*domain.Location, error) {
	location := domain.Location{}
	err := r.db.NewSelect().
		Model(&location).
		Where("\"location\".id = ? AND \"location\".game_id = ? AND \"location\".deleted IS NULL", locationID, gameID).
		Relation("Records").
		Relation("Records.Quest").
		Scan(ctx)
	if err == sql.ErrNoRows {
		return nil, nil
	} else if err != nil {
		return nil, err
	}

	return &location, nil
}

func (r *EntitiesRepo) GetCurrentGameCharByExt(ctx context.Context, gameID int, charExt string) (*domain.Char, error) {
	char := domain.Char{}
	err := r.db.NewSelect().
		Model(&char).
		Where("\"char\".ext = ? AND \"char\".game_id = ? AND \"char\".deleted IS NULL", charExt, gameID).
		Relation("Records").
		Relation("Records.Quest").
		Scan(ctx)
	if err == sql.ErrNoRows {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	return &char, nil
}

func (r *EntitiesRepo) GetCurrentGameNPCByExt(ctx context.Context, gameID int, npcExt string) (*domain.NPC, error) {
	npc := domain.NPC{}
	err := r.db.NewSelect().
		Model(&npc).
		Where("\"npc\".ext = ? AND \"npc\".game_id = ? AND \"npc\".deleted IS NULL", npcExt, gameID).
		Relation("Records").
		Relation("Records.Quest").
		Scan(ctx)
	if err == sql.ErrNoRows {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	return &npc, nil
}

func (r *EntitiesRepo) GetCurrentGameLocationByExt(ctx context.Context, gameID int, locationExt string) (*domain.Location, error) {
	location := domain.Location{}
	err := r.db.NewSelect().
		Model(&location).
		Where("\"location\".ext = ? AND \"location\".game_id = ? AND \"location\".deleted IS NULL", locationExt, gameID).
		Relation("Records").
		Relation("Records.Quest").
		Scan(ctx)
	if err == sql.ErrNoRows {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	return &location, nil
}

func (r *EntitiesRepo) GetCurrentGameLocationChildrenByID(ctx context.Context, gameID, locationID, playerID int) ([]domain.Location, error) {
	var locations []domain.Location
	err := r.db.NewSelect().
		Model(&locations).
		Where("game_id = ? AND pid = ? AND deleted IS NULL AND (hidden_by = 0 OR hidden_by = ?)", gameID, locationID, playerID).
		Scan(ctx, &locations)
	if err == sql.ErrNoRows {
		return nil, nil
	} else if err != nil {
		return nil, err
	}

	return locations, nil
}

func (r *EntitiesRepo) CreateChar(ctx context.Context, char *domain.Char) (*domain.Char, error) {
	_, err := r.db.NewInsert().
		Model(char).
		Column("name", "title", "description", "hidden_by", "player_id", "game_id").
		Returning("*").
		Exec(ctx, char)
	if err == sql.ErrNoRows {
		return nil, nil
	} else if err != nil {
		return nil, err
	}

	return char, nil
}

func (r *EntitiesRepo) CreateNPC(ctx context.Context, npc *domain.NPC) (*domain.NPC, error) {
	_, err := r.db.NewInsert().
		Model(npc).
		Column("name", "title", "description", "hidden_by", "created_by_id", "game_id").
		Returning("*").
		Exec(ctx, npc)
	if err == sql.ErrNoRows {
		return nil, nil
	} else if err != nil {
		return nil, err
	}

	return npc, nil
}

func (r *EntitiesRepo) CreateLocation(ctx context.Context, location *domain.Location) (*domain.Location, error) {
	_, err := r.db.NewInsert().
		Model(location).
		Column("name", "title", "description", "hidden_by", "created_by_id", "game_id", "pid").
		Returning("*").
		Exec(ctx, location)
	if err == sql.ErrNoRows {
		return nil, nil
	} else if err != nil {
		return nil, err
	}

	return location, nil
}

func (r *EntitiesRepo) EditChar(ctx context.Context, charUpdate *dto.CharUpdate, playerID, gameID int) (*domain.Char, error) {
	var char domain.Char

	_, err := r.db.NewUpdate().
		Model(&char).
		Where("ext = ? AND game_id = ? AND deleted IS NULL", charUpdate.ExtID, gameID).
		Where("(hidden_by = 0 OR hidden_by = ?)", playerID).
		Set("name = ?", charUpdate.Name).
		Set("title = ?", charUpdate.Title).
		Set("description = ?", charUpdate.Description).
		Set("hidden_by = ?", gewiutils.TernaryInt(charUpdate.Hidden, playerID, 0)).
		Returning("*").
		Exec(ctx)
	if err == sql.ErrNoRows {
		return nil, nil
	} else if err != nil {
		return nil, err
	}

	return &char, nil
}

func (r *EntitiesRepo) EditNPC(ctx context.Context, npcUpdate *dto.NPCUpdate, playerID, gameID int) (*domain.NPC, error) {
	var npc domain.NPC

	_, err := r.db.NewUpdate().
		Model(&npc).
		Where("ext = ? AND game_id = ? AND deleted IS NULL", npcUpdate.ExtID, gameID).
		Where("(hidden_by = 0 OR hidden_by = ?)", playerID).
		Set("name = ?", npcUpdate.Name).
		Set("title = ?", npcUpdate.Title).
		Set("description = ?", npcUpdate.Description).
		Set("hidden_by = ?", gewiutils.TernaryInt(npcUpdate.Hidden, playerID, 0)).
		Returning("*").
		Exec(ctx)
	if err == sql.ErrNoRows {
		return nil, nil
	} else if err != nil {
		return nil, err
	}

	return &npc, nil
}

func (r *EntitiesRepo) EditLocation(ctx context.Context, locationUpdate *dto.LocationUpdate, playerID, gameID int) (*domain.Location, error) {
	var location domain.Location

	_, err := r.db.NewUpdate().
		Model(&location).
		Where("ext = ? AND game_id = ? AND deleted IS NULL", locationUpdate.ExtID, gameID).
		Where("(hidden_by = 0 OR hidden_by = ?)", playerID).
		Set("name = ?", locationUpdate.Name).
		Set("title = ?", locationUpdate.Title).
		Set("description = ?", locationUpdate.Description).
		Set("hidden_by = ?", gewiutils.TernaryInt(locationUpdate.Hidden, playerID, 0)).
		Set("pid = ?", locationUpdate.ParentID).
		Returning("*").
		Exec(ctx)
	if err == sql.ErrNoRows {
		return nil, nil
	} else if err != nil {
		return nil, err
	}

	return &location, nil
}

func (r *EntitiesRepo) GetCurrentGameSuggestionList(ctx context.Context, gameID, playerID int) ([]dto.Suggestion, error) {
	suggestions := []dto.Suggestion{}

	err := r.db.NewRaw(
		`SELECT
			ext,
			CONCAT('char:', ext) as sid,
			'char' as type,
			name,
			CASE
				WHEN hidden_by = 0 OR hidden_by = ?0 THEN false
				ELSE true
			END as secret
		FROM char
		WHERE game_id = ?1 AND deleted IS NULL

		UNION ALL

		SELECT
			ext,
			CONCAT('npc:', ext) as sid,
			'npc' as type,
			name,
			CASE
				WHEN hidden_by = 0 OR hidden_by = ?0 THEN false
				ELSE true
			END as secret
		FROM npc
		WHERE game_id = ?1 AND deleted IS NULL

		UNION ALL

		SELECT
			ext,
			CONCAT('location:', ext) as sid,
			'location' as type,
			name,
			CASE
				WHEN hidden_by = 0 OR hidden_by = ?0 THEN false
				ELSE true
			END as secret
		FROM location
		WHERE game_id = ?1 AND deleted IS NULL`,
		playerID, gameID,
	).Scan(ctx, &suggestions)

	return suggestions, err
}
