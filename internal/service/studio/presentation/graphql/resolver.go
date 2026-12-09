package graphql

import (
	"context"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/pagination"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/command"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query"
)

// 実装は query.OperatorHandler
type OperatorReader interface {
	Me(ctx context.Context) (query.Operator, error)
	List(ctx context.Context, first *int, after *string) (pagination.Connection[query.Operator], error)
}

// 実装は command.GameRulesHandler
type GameRulesRegisterer interface {
	Register(ctx context.Context, name string, values command.GameRulesValuesInput) (uuid.UUID, error)
}

// 実装は query.GameRulesHandler
type GameRulesReader interface {
	GetDefault(ctx context.Context) (query.GameRules, error)
}

// 実装は command.StudioRulesHandler
type StudioRulesRegisterer interface {
	Register(ctx context.Context, name string, values command.StudioRulesValuesInput) (uuid.UUID, error)
}

// 実装は query.StudioRulesHandler
type StudioRulesReader interface {
	GetDefault(ctx context.Context) (query.StudioRules, error)
}

// 実装は command.CardHandler
type CardCommands interface {
	RegisterCreature(ctx context.Context, name string) (command.RegisteredCreature, error)
	RegisterItem(ctx context.Context, name string) (command.RegisteredItem, error)
	RegisterSpell(ctx context.Context, name string) (command.RegisteredSpell, error)
	Publish(ctx context.Context, id uuid.UUID, revision int64) (command.ChangedCard, error)
	Retire(ctx context.Context, id uuid.UUID, revision int64) (command.ChangedCard, error)
	ChangeCost(ctx context.Context, id uuid.UUID, revision int64, cost int) (command.ChangedCard, error)
	ChangeRarity(ctx context.Context, id uuid.UUID, revision int64, rarity string) (command.ChangedCard, error)
	ChangeCreatureElements(ctx context.Context, id uuid.UUID, revision int64, elements []string) (command.ChangedCard, error)
	ChangeCreatureStats(ctx context.Context, id uuid.UUID, revision int64, attack, hitPoints int) (command.ChangedCard, error)
	ChangeCreaturePlacementRestrictions(ctx context.Context, id uuid.UUID, revision int64, restrictions []string) (command.ChangedCard, error)
	ChangeCreatureItemRestrictions(ctx context.Context, id uuid.UUID, revision int64, restrictions []string) (command.ChangedCard, error)
	ChangeCreatureEffects(ctx context.Context, id uuid.UUID, revision int64, effects []command.Effect) (command.ChangedCard, error)
	ChangeItemCategory(ctx context.Context, id uuid.UUID, revision int64, category string) (command.ChangedCard, error)
	ChangeItemEffects(ctx context.Context, id uuid.UUID, revision int64, effects []command.Effect) (command.ChangedCard, error)
	ChangeSpellEffect(ctx context.Context, id uuid.UUID, revision int64, effect command.SpellEffect) (command.ChangedCard, error)
}

// 実装は query.CardHandler
type CardReader interface {
	Get(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]query.Card, error)
	List(ctx context.Context, filter query.CardFilter, first *int, after *string) (pagination.Connection[query.Card], error)
}

// DCB での作り直しの途中（core#220）。操作は Step ごとに足し、まだの resolver は gqlgen の雛形（panic）のまま
type Resolver struct {
	operators         OperatorReader
	gameRules         GameRulesRegisterer
	gameRulesReader   GameRulesReader
	studioRules       StudioRulesRegisterer
	studioRulesReader StudioRulesReader
	cardCommands      CardCommands
	cards             CardReader
}

func NewResolver(
	operators OperatorReader,
	gameRules GameRulesRegisterer, gameRulesReader GameRulesReader,
	studioRules StudioRulesRegisterer, studioRulesReader StudioRulesReader,
	cardCommands CardCommands, cards CardReader,
) *Resolver {
	return &Resolver{
		operators:         operators,
		gameRules:         gameRules,
		gameRulesReader:   gameRulesReader,
		studioRules:       studioRules,
		studioRulesReader: studioRulesReader,
		cardCommands:      cardCommands,
		cards:             cards,
	}
}
