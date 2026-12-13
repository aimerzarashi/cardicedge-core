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

// 実装は command.GameRuleHandler
type GameRuleCommands interface {
	Register(ctx context.Context, name string) (command.ChangedGameRule, error)
	ChangePlayerSpec(ctx context.Context, id uuid.UUID, revision int64, values command.GameRulePlayerSpecInput) (command.ChangedGameRule, error)
	ChangeMatchSpec(ctx context.Context, id uuid.UUID, revision int64, values command.GameRuleMatchSpecInput) (command.ChangedGameRule, error)
}

// 実装は query.GameRuleHandler
type GameRuleReader interface {
	List(ctx context.Context, first *int, after *string) (pagination.Connection[query.GameRule], error)
	Get(ctx context.Context, id uuid.UUID) (query.GameRule, error)
}

// 実装は command.StudioRuleHandler
type StudioRuleCommands interface {
	Register(ctx context.Context, name string) (command.ChangedStudioRule, error)
	ChangeBoardSpec(ctx context.Context, id uuid.UUID, revision int64, values command.StudioRuleBoardSpecInput) (command.ChangedStudioRule, error)
}

// 実装は query.StudioRuleHandler
type StudioRuleReader interface {
	List(ctx context.Context, first *int, after *string) (pagination.Connection[query.StudioRule], error)
	Get(ctx context.Context, id uuid.UUID) (query.StudioRule, error)
}

// 実装は command.CardHandler
type CardCommands interface {
	RegisterCreature(ctx context.Context, name string) (command.RegisteredCreature, error)
	RegisterItem(ctx context.Context, name string) (command.RegisteredItem, error)
	RegisterSpell(ctx context.Context, name string) (command.RegisteredSpell, error)
	Publish(ctx context.Context, id uuid.UUID, revision int64) (command.ChangedCard, error)
	Retire(ctx context.Context, id uuid.UUID, revision int64) (command.ChangedCard, error)
	Rename(ctx context.Context, id uuid.UUID, revision int64, name string) (command.ChangedCard, error)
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

// 実装は command.GrantDeckHandler
type GrantDeckCommands interface {
	Register(ctx context.Context, name string) (command.ChangedGrantDeck, error)
	Rename(ctx context.Context, id uuid.UUID, revision int64, name string) (command.ChangedGrantDeck, error)
	SetCardCounts(ctx context.Context, id uuid.UUID, revision int64, cards []command.CardCountInput) (command.ChangedGrantDeck, error)
	Publish(ctx context.Context, id uuid.UUID, revision int64) (command.ChangedGrantDeck, error)
	Retire(ctx context.Context, id uuid.UUID, revision int64) (command.ChangedGrantDeck, error)
	Delete(ctx context.Context, id uuid.UUID, revision int64) error
}

// 実装は command.NPCDeckHandler
type NPCDeckCommands interface {
	Register(ctx context.Context, name string) (command.ChangedNPCDeck, error)
	Rename(ctx context.Context, id uuid.UUID, revision int64, name string) (command.ChangedNPCDeck, error)
	SetCardCounts(ctx context.Context, id uuid.UUID, revision int64, cards []command.CardCountInput) (command.ChangedNPCDeck, error)
	Publish(ctx context.Context, id uuid.UUID, revision int64) (command.ChangedNPCDeck, error)
	Retire(ctx context.Context, id uuid.UUID, revision int64) (command.ChangedNPCDeck, error)
	Delete(ctx context.Context, id uuid.UUID, revision int64) error
}

// 実装は query.GrantDeckHandler・query.NPCDeckHandler
type DeckReader interface {
	List(ctx context.Context, filter query.DeckFilter, first *int, after *string) (pagination.Connection[query.Deck], error)
	Get(ctx context.Context, id uuid.UUID) (query.Deck, error)
}

// 実装は command.BoardHandler
type BoardCommands interface {
	Register(ctx context.Context, name string) (command.ChangedBoard, error)
	Rename(ctx context.Context, id uuid.UUID, revision int64, name string) (command.ChangedBoard, error)
	ChangeLayout(ctx context.Context, id uuid.UUID, revision int64, layout command.BoardLayoutInput) (command.ChangedBoard, error)
	CheckLayout(ctx context.Context, layout command.BoardLayoutInput) ([]command.BoardPublishProblem, error)
	ChangeDefaultRules(ctx context.Context, id uuid.UUID, revision int64, rules command.BoardDefaultRulesInput) (command.ChangedBoard, error)
	Publish(ctx context.Context, id uuid.UUID, revision int64) (command.ChangedBoard, error)
	Retire(ctx context.Context, id uuid.UUID, revision int64) (command.ChangedBoard, error)
	Delete(ctx context.Context, id uuid.UUID, revision int64) error
}

// 実装は query.BoardHandler
type BoardReader interface {
	List(ctx context.Context, filter query.BoardFilter, first *int, after *string) (pagination.Connection[query.Board], error)
	Get(ctx context.Context, id uuid.UUID) (query.Board, error)
	SizeRange(ctx context.Context) (query.BoardSizeRange, error)
}

// 実装は command.NPCMindsetHandler
type NPCMindsetCommands interface {
	Register(ctx context.Context, name string) (command.ChangedNPCMindset, error)
	Rename(ctx context.Context, id uuid.UUID, revision int64, name string) (command.ChangedNPCMindset, error)
	SetActionWeights(ctx context.Context, id uuid.UUID, revision int64, weights []command.ActionWeightInput) (command.ChangedNPCMindset, error)
	SetCriterionWeights(ctx context.Context, id uuid.UUID, revision int64, weights []command.CriterionWeightInput) (command.ChangedNPCMindset, error)
	Publish(ctx context.Context, id uuid.UUID, revision int64) (command.ChangedNPCMindset, error)
	Retire(ctx context.Context, id uuid.UUID, revision int64) (command.ChangedNPCMindset, error)
	Delete(ctx context.Context, id uuid.UUID, revision int64) error
}

// 実装は query.NPCMindsetHandler
type NPCMindsetReader interface {
	List(ctx context.Context, filter query.NPCMindsetFilter, first *int, after *string) (pagination.Connection[query.NPCMindset], error)
	Get(ctx context.Context, id uuid.UUID) (query.NPCMindset, error)
}

// 実装は command.NPCAvatarHandler
type NPCAvatarCommands interface {
	Register(ctx context.Context, name string) (command.ChangedNPCAvatar, error)
	Rename(ctx context.Context, id uuid.UUID, revision int64, name string) (command.ChangedNPCAvatar, error)
	SetDecks(ctx context.Context, id uuid.UUID, revision int64, deckIDs []uuid.UUID) (command.ChangedNPCAvatar, error)
	SetMindsets(ctx context.Context, id uuid.UUID, revision int64, mindsetIDs []uuid.UUID) (command.ChangedNPCAvatar, error)
	Publish(ctx context.Context, id uuid.UUID, revision int64) (command.ChangedNPCAvatar, error)
	Retire(ctx context.Context, id uuid.UUID, revision int64) (command.ChangedNPCAvatar, error)
	Delete(ctx context.Context, id uuid.UUID, revision int64) error
}

// 実装は query.NPCAvatarHandler
type NPCAvatarReader interface {
	List(ctx context.Context, filter query.NPCAvatarFilter, first *int, after *string) (pagination.Connection[query.NPCAvatar], error)
	Get(ctx context.Context, id uuid.UUID) (query.NPCAvatar, error)
}

// 実装は command.StarterSetHandler
type StarterSetCommands interface {
	Register(ctx context.Context, name string) (command.ChangedStarterSet, error)
	Rename(ctx context.Context, id uuid.UUID, revision int64, name string) (command.ChangedStarterSet, error)
	SetGrantDecks(ctx context.Context, id uuid.UUID, revision int64, grantDeckIDs []uuid.UUID) (command.ChangedStarterSet, error)
	SetUnlockBoards(ctx context.Context, id uuid.UUID, revision int64, boardIDs []uuid.UUID) (command.ChangedStarterSet, error)
	SetUnlockNPCAvatars(ctx context.Context, id uuid.UUID, revision int64, npcAvatarIDs []uuid.UUID) (command.ChangedStarterSet, error)
	Publish(ctx context.Context, id uuid.UUID, revision int64) (command.ChangedStarterSet, error)
	Retire(ctx context.Context, id uuid.UUID, revision int64) (command.ChangedStarterSet, error)
	Delete(ctx context.Context, id uuid.UUID, revision int64) error
}

// 実装は query.StarterSetHandler
type StarterSetReader interface {
	List(ctx context.Context, filter query.StarterSetFilter, first *int, after *string) (pagination.Connection[query.StarterSet], error)
	Get(ctx context.Context, id uuid.UUID) (query.StarterSet, error)
}

// DCB での作り直しの途中（core#220）。操作は Step ごとに足し、まだの resolver は gqlgen の雛形（panic）のまま
type Resolver struct {
	operators         OperatorReader
	gameRule          GameRuleCommands
	gameRuleReader    GameRuleReader
	studioRule        StudioRuleCommands
	studioRuleReader  StudioRuleReader
	cardCommands      CardCommands
	cards             CardReader
	grantDecks        GrantDeckCommands
	grantDecksReader  DeckReader
	npcDecks          NPCDeckCommands
	npcDecksReader    DeckReader
	boards            BoardCommands
	boardsReader      BoardReader
	npcMindsets       NPCMindsetCommands
	npcMindsetsReader NPCMindsetReader
	npcAvatars        NPCAvatarCommands
	npcAvatarsReader  NPCAvatarReader
	starterSets       StarterSetCommands
	starterSetsReader StarterSetReader
}

func NewResolver(
	operators OperatorReader,
	gameRule GameRuleCommands, gameRuleReader GameRuleReader,
	studioRule StudioRuleCommands, studioRuleReader StudioRuleReader,
	cardCommands CardCommands, cards CardReader,
	grantDecks GrantDeckCommands, grantDecksReader DeckReader,
	npcDecks NPCDeckCommands, npcDecksReader DeckReader,
	boards BoardCommands, boardsReader BoardReader,
	npcMindsets NPCMindsetCommands, npcMindsetsReader NPCMindsetReader,
	npcAvatars NPCAvatarCommands, npcAvatarsReader NPCAvatarReader,
	starterSets StarterSetCommands, starterSetsReader StarterSetReader,
) *Resolver {
	return &Resolver{
		operators:         operators,
		gameRule:          gameRule,
		gameRuleReader:    gameRuleReader,
		studioRule:        studioRule,
		studioRuleReader:  studioRuleReader,
		cardCommands:      cardCommands,
		cards:             cards,
		grantDecks:        grantDecks,
		grantDecksReader:  grantDecksReader,
		npcDecks:          npcDecks,
		npcDecksReader:    npcDecksReader,
		boards:            boards,
		boardsReader:      boardsReader,
		npcMindsets:       npcMindsets,
		npcMindsetsReader: npcMindsetsReader,
		npcAvatars:        npcAvatars,
		npcAvatarsReader:  npcAvatarsReader,
		starterSets:       starterSets,
		starterSetsReader: starterSetsReader,
	}
}
