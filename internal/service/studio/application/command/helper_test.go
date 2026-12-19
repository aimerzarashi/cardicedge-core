package command_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/gamerule"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domaindef"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/eventstore"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/identifier"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/command"
)

// デッキのコマンドのテストの道具。ルールは合計 5 枚・同じカードは 3 枚まで（既定の 40 枚より小さくして確かめる）
type deckTest struct {
	store       domain.EventStore
	registry    *domaindef.Registry
	cards       *command.CardHandler
	presetDecks *command.PresetDeckHandler
	npcDecks    *command.NPCDeckHandler
	rules       gamerule.MatchSpec
}

func newDeckTest(t *testing.T, ctx context.Context) deckTest {
	t.Helper()
	registry, err := domaindef.Load(ctx)
	require.NoError(t, err)
	store, err := eventstore.New(registry, card.Types(), presetdeck.Types(), npcdeck.Types())
	require.NoError(t, err)
	rules := gamerule.DefaultMatchSpec()
	rules.TotalCardCount, err = card.NewDeckTotalCount(5)
	require.NoError(t, err)
	rules.MaxCardDuplicates, err = card.NewMaxDeckQuantity(3)
	require.NoError(t, err)
	getRules := func(context.Context) (gamerule.MatchSpec, error) { return rules, nil }
	cardIdentifier := identifier.New(registry, card.NewID)
	return deckTest{
		store:       store,
		registry:    registry,
		cards:       command.NewCardHandler(store, cardIdentifier, time.Now),
		presetDecks: command.NewPresetDeckHandler(store, identifier.New(registry, presetdeck.NewID), cardIdentifier, getRules, time.Now),
		npcDecks:    command.NewNPCDeckHandler(store, identifier.New(registry, npcdeck.NewID), cardIdentifier, getRules, time.Now),
		rules:       rules,
	}
}

// 公開中のクリーチャーを n 枚作り、公開 ID を返す
func (d deckTest) publishedCards(t *testing.T, ctx context.Context, n int) []uuid.UUID {
	t.Helper()
	ids := make([]uuid.UUID, n)
	for i := range n {
		registered, err := d.cards.RegisterCreature(ctx, uniqueCardName())
		require.NoError(t, err)
		_, err = d.cards.Publish(ctx, registered.ID, registered.Revision)
		require.NoError(t, err)
		ids[i] = registered.ID
	}
	return ids
}

// first を 3 枚・second を 2 枚（合計 5 枚）入れて公開したプリセットデッキ
func (d deckTest) publishedPresetDeck(t *testing.T, ctx context.Context, first, second uuid.UUID) command.ChangedPresetDeck {
	t.Helper()
	registered, err := d.presetDecks.Register(ctx, uniqueCardName())
	require.NoError(t, err)
	counted, err := d.presetDecks.SetCardCounts(ctx, registered.ID, registered.Revision, []command.CardCountInput{{CardID: first, Count: 3}, {CardID: second, Count: 2}})
	require.NoError(t, err)
	published, err := d.presetDecks.Publish(ctx, registered.ID, counted.Revision)
	require.NoError(t, err)
	return published
}

func (d deckTest) cardID(t *testing.T, ctx context.Context, publicID uuid.UUID) card.ID {
	t.Helper()
	cardID, err := identifier.New(d.registry, card.NewID).Resolve(ctx, publicID)
	require.NoError(t, err)
	return cardID
}

func (d deckTest) cardPosition(t *testing.T, ctx context.Context, publicID uuid.UUID) int64 {
	t.Helper()
	return loadCardPosition(t, ctx, d.store, publicID)
}

func (d deckTest) quantity(t *testing.T, value int) card.DeckQuantity {
	t.Helper()
	quantity, err := card.NewDeckQuantity(value, d.rules.MaxCardDuplicates)
	require.NoError(t, err)
	return quantity
}

func (d deckTest) presetDeckID(t *testing.T, ctx context.Context, publicID uuid.UUID) presetdeck.ID {
	t.Helper()
	presetDeckID, err := identifier.New(d.registry, presetdeck.NewID).Resolve(ctx, publicID)
	require.NoError(t, err)
	return presetDeckID
}

// コマンドと同じく、コマンドのタグで読んで、状態と画面の revision と比べる位置を返す
func loadPresetDeckState[S any](t *testing.T, ctx context.Context, d deckTest, command domain.Command[S]) (S, int64) {
	t.Helper()
	loaded, err := d.store.Load(ctx, append(command.RevisionTags(), command.ReferenceTags()...)...)
	require.NoError(t, err)
	state, err := command.Evolve(loaded)
	require.NoError(t, err)
	return state, domain.LastPositionOf(command.RevisionTags(), loaded)
}

func (d deckTest) loadPresetDeckCards(t *testing.T, ctx context.Context, publicID uuid.UUID) presetdeck.SetCardCountsState {
	t.Helper()
	command := presetdeck.SetCardCountsCommand{PresetDeckID: d.presetDeckID(t, ctx, publicID)}
	state, _ := loadPresetDeckState(t, ctx, d, command)
	return state
}

func (d deckTest) loadPresetDeckStatus(t *testing.T, ctx context.Context, publicID uuid.UUID) presetdeck.Status {
	t.Helper()
	state, _ := loadPresetDeckState(t, ctx, d, presetdeck.PublishCommand{PresetDeckID: d.presetDeckID(t, ctx, publicID)})
	registered, ok := state.Lifecycle.(presetdeck.Registered)
	require.True(t, ok)
	return registered.Status
}

// 名前の変更のコマンドで読んだ今の名前と、名前のイベントの位置
func (d deckTest) loadPresetDeckName(t *testing.T, ctx context.Context, publicID uuid.UUID, nameValue string) (presetdeck.RenameState, int64) {
	t.Helper()
	name, err := presetdeck.NewName(nameValue)
	require.NoError(t, err)
	return loadPresetDeckState(t, ctx, d, presetdeck.RenameCommand{PresetDeckID: d.presetDeckID(t, ctx, publicID), Name: name})
}

// first を 3 枚・second を 2 枚（合計 5 枚）入れて公開した NPC のデッキ
func (d deckTest) publishedNPCDeck(t *testing.T, ctx context.Context, first, second uuid.UUID) command.ChangedNPCDeck {
	t.Helper()
	registered, err := d.npcDecks.Register(ctx, uniqueCardName())
	require.NoError(t, err)
	counted, err := d.npcDecks.SetCardCounts(ctx, registered.ID, registered.Revision, []command.CardCountInput{{CardID: first, Count: 3}, {CardID: second, Count: 2}})
	require.NoError(t, err)
	published, err := d.npcDecks.Publish(ctx, registered.ID, counted.Revision)
	require.NoError(t, err)
	return published
}

func (d deckTest) npcDeckID(t *testing.T, ctx context.Context, publicID uuid.UUID) npcdeck.ID {
	t.Helper()
	npcDeckID, err := identifier.New(d.registry, npcdeck.NewID).Resolve(ctx, publicID)
	require.NoError(t, err)
	return npcDeckID
}

// コマンドと同じく、コマンドのタグで読んで、状態と画面の revision と比べる位置を返す
func loadNPCDeckState[S any](t *testing.T, ctx context.Context, d deckTest, command domain.Command[S]) (S, int64) {
	t.Helper()
	loaded, err := d.store.Load(ctx, append(command.RevisionTags(), command.ReferenceTags()...)...)
	require.NoError(t, err)
	state, err := command.Evolve(loaded)
	require.NoError(t, err)
	return state, domain.LastPositionOf(command.RevisionTags(), loaded)
}

func (d deckTest) loadNPCDeckCards(t *testing.T, ctx context.Context, publicID uuid.UUID) npcdeck.SetCardCountsState {
	t.Helper()
	command := npcdeck.SetCardCountsCommand{NPCDeckID: d.npcDeckID(t, ctx, publicID)}
	state, _ := loadNPCDeckState(t, ctx, d, command)
	return state
}

func (d deckTest) loadNPCDeckStatus(t *testing.T, ctx context.Context, publicID uuid.UUID) npcdeck.Status {
	t.Helper()
	state, _ := loadNPCDeckState(t, ctx, d, npcdeck.PublishCommand{NPCDeckID: d.npcDeckID(t, ctx, publicID)})
	registered, ok := state.Lifecycle.(npcdeck.Registered)
	require.True(t, ok)
	return registered.Status
}

// 名前の変更のコマンドで読んだ今の名前と、名前のイベントの位置
func (d deckTest) loadNPCDeckName(t *testing.T, ctx context.Context, publicID uuid.UUID, nameValue string) (npcdeck.RenameState, int64) {
	t.Helper()
	name, err := npcdeck.NewName(nameValue)
	require.NoError(t, err)
	return loadNPCDeckState(t, ctx, d, npcdeck.RenameCommand{NPCDeckID: d.npcDeckID(t, ctx, publicID), Name: name})
}
