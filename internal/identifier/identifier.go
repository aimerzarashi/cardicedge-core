package identifier

import (
	"context"
	"database/sql"
	"errors"

	"github.com/aarondl/sqlboiler/v4/boil"
	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domaindef"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/orm/sqlboiler/models"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
)

type identifier[I domain.ID] struct {
	registry *domaindef.Registry
	newID    func(int64) (I, error)
}

func New[I domain.ID](registry *domaindef.Registry, newID func(int64) (I, error)) domain.Identifier[I] {
	return &identifier[I]{registry: registry, newID: newID}
}

// 公開 ID は DB の既定の値で振る
func (i *identifier[I]) Issue(ctx context.Context) (I, uuid.UUID, error) {
	var zero I
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return zero, uuid.UUID{}, err
	}
	entityTypeID, err := i.registry.EntityTypeID(zero.EntityType())
	if err != nil {
		return zero, uuid.UUID{}, err
	}

	row := &models.DomainEntity{EntityTypeID: entityTypeID.Int16()}
	if err := row.Insert(ctx, exec, boil.Whitelist(models.DomainEntityColumns.EntityTypeID)); err != nil {
		return zero, uuid.UUID{}, err
	}
	id, err := i.newID(row.ID)
	if err != nil {
		return zero, uuid.UUID{}, err
	}
	publicID, err := uuid.Parse(row.PublicID)
	if err != nil {
		return zero, uuid.UUID{}, err
	}
	return id, publicID, nil
}

// 種類の違う entity の公開 ID は、無いものとして扱う
func (i *identifier[I]) Resolve(ctx context.Context, publicID uuid.UUID) (I, error) {
	var zero I
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return zero, err
	}
	entityTypeID, err := i.registry.EntityTypeID(zero.EntityType())
	if err != nil {
		return zero, err
	}
	row, err := models.DomainEntities(
		models.DomainEntityWhere.EntityTypeID.EQ(entityTypeID.Int16()),
		models.DomainEntityWhere.PublicID.EQ(publicID.String()),
	).One(ctx, exec)
	if errors.Is(err, sql.ErrNoRows) {
		return zero, domain.ErrEntityNotFound
	}
	if err != nil {
		return zero, err
	}
	return i.newID(row.ID)
}

// 種類の違う entity の公開 ID は、無いものとして扱う（Resolve と同じ）
func (i *identifier[I]) ResolveAll(ctx context.Context, publicIDs []uuid.UUID) (map[uuid.UUID]I, error) {
	resolved := make(map[uuid.UUID]I, len(publicIDs))
	if len(publicIDs) == 0 {
		return resolved, nil
	}
	var zero I
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return nil, err
	}
	entityTypeID, err := i.registry.EntityTypeID(zero.EntityType())
	if err != nil {
		return nil, err
	}
	values := make([]string, len(publicIDs))
	for n, publicID := range publicIDs {
		values[n] = publicID.String()
	}
	rows, err := models.DomainEntities(
		models.DomainEntityWhere.EntityTypeID.EQ(entityTypeID.Int16()),
		models.DomainEntityWhere.PublicID.IN(values),
	).All(ctx, exec)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		publicID, err := uuid.Parse(row.PublicID)
		if err != nil {
			return nil, err
		}
		id, err := i.newID(row.ID)
		if err != nil {
			return nil, err
		}
		resolved[publicID] = id
	}
	return resolved, nil
}

// 種類の違う entity の内部 ID は、無いものとして扱う
func (i *identifier[I]) PublicID(ctx context.Context, id I) (uuid.UUID, error) {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return uuid.UUID{}, err
	}
	entityTypeID, err := i.registry.EntityTypeID(id.EntityType())
	if err != nil {
		return uuid.UUID{}, err
	}
	row, err := models.DomainEntities(
		models.DomainEntityWhere.EntityTypeID.EQ(entityTypeID.Int16()),
		models.DomainEntityWhere.ID.EQ(id.Int64()),
	).One(ctx, exec)
	if errors.Is(err, sql.ErrNoRows) {
		return uuid.UUID{}, domain.ErrEntityNotFound
	}
	if err != nil {
		return uuid.UUID{}, err
	}
	return uuid.Parse(row.PublicID)
}

// 種類の違う entity の内部 ID は、無いものとして扱う（PublicID と同じ）
func (i *identifier[I]) PublicIDs(ctx context.Context, ids []I) (map[I]uuid.UUID, error) {
	publicIDs := make(map[I]uuid.UUID, len(ids))
	if len(ids) == 0 {
		return publicIDs, nil
	}
	var zero I
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return nil, err
	}
	entityTypeID, err := i.registry.EntityTypeID(zero.EntityType())
	if err != nil {
		return nil, err
	}
	values := make([]int64, len(ids))
	for n, id := range ids {
		values[n] = id.Int64()
	}
	rows, err := models.DomainEntities(
		models.DomainEntityWhere.EntityTypeID.EQ(entityTypeID.Int16()),
		models.DomainEntityWhere.ID.IN(values),
	).All(ctx, exec)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		publicID, err := uuid.Parse(row.PublicID)
		if err != nil {
			return nil, err
		}
		id, err := i.newID(row.ID)
		if err != nil {
			return nil, err
		}
		publicIDs[id] = publicID
	}
	return publicIDs, nil
}
