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
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domaindef"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/eventstore"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/identifier"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/command"
)

// デッキのコマンドのテストの道具。ルールは合計 5 枚・同じカードは 3 枚まで（既定の 40 枚より小さくして確かめる）
type deckTest struct {
	store      domain.EventStore
	registry   *domaindef.Registry
	cards      *command.CardHandler
	grantDecks *command.GrantDeckHandler
	npcDecks   *command.NPCDeckHandler
	rules      gamerule.MatchSpec
}

func newDeckTest(t *testing.T, ctx context.Context) deckTest {
	t.Helper()
	registry, err := domaindef.Load(ctx)
	require.NoError(t, err)
	store, err := eventstore.New(registry, card.Types(), grantdeck.Types(), npcdeck.Types())
	require.NoError(t, err)
	rules := gamerule.DefaultMatchSpec()
	rules.TotalCardCount, err = card.NewDeckTotalCount(5)
	require.NoError(t, err)
	rules.MaxCardDuplicates, err = card.NewMaxDeckQuantity(3)
	require.NoError(t, err)
	getRules := func(context.Context) (gamerule.MatchSpec, error) { return rules, nil }
	cardIdentifier := identifier.New(registry, card.NewID)
	return deckTest{
		store:      store,
		registry:   registry,
		cards:      command.NewCardHandler(store, cardIdentifier, time.Now),
		grantDecks: command.NewGrantDeckHandler(store, identifier.New(registry, grantdeck.NewID), cardIdentifier, getRules, time.Now),
		npcDecks:   command.NewNPCDeckHandler(store, identifier.New(registry, npcdeck.NewID), cardIdentifier, getRules, time.Now),
		rules:      rules,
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

// first を 3 枚・second を 2 枚（合計 5 枚）入れて公開した配布デッキ
func (d deckTest) publishedGrantDeck(t *testing.T, ctx context.Context, first, second uuid.UUID) command.ChangedGrantDeck {
	t.Helper()
	registered, err := d.grantDecks.Register(ctx, uniqueCardName())
	require.NoError(t, err)
	counted, err := d.grantDecks.SetCardCounts(ctx, registered.ID, registered.Revision, []command.CardCountInput{{CardID: first, Count: 3}, {CardID: second, Count: 2}})
	require.NoError(t, err)
	published, err := d.grantDecks.Publish(ctx, registered.ID, counted.Revision)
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

func (d deckTest) grantDeckID(t *testing.T, ctx context.Context, publicID uuid.UUID) grantdeck.ID {
	t.Helper()
	grantDeckID, err := identifier.New(d.registry, grantdeck.NewID).Resolve(ctx, publicID)
	require.NoError(t, err)
	return grantDeckID
}

// コマンドと同じく、コマンドの境界で読んで、状態と画面の revision と比べる位置を返す
func loadGrantDeckState[S any](t *testing.T, ctx context.Context, d deckTest, publicID uuid.UUID, boundaryOf func(grantdeck.ID) domain.Boundary[S]) (S, int64) {
	t.Helper()
	b := boundaryOf(d.grantDeckID(t, ctx, publicID))
	loaded, err := d.store.Load(ctx, b.Tags()...)
	require.NoError(t, err)
	state, err := b.Evolve(loaded)
	require.NoError(t, err)
	return state, b.Position(loaded)
}

func (d deckTest) loadGrantDeckCards(t *testing.T, ctx context.Context, publicID uuid.UUID) grantdeck.GrantDeckSetCardCountsState {
	t.Helper()
	state, _ := loadGrantDeckState(t, ctx, d, publicID, func(grantDeckID grantdeck.ID) domain.Boundary[grantdeck.GrantDeckSetCardCountsState] {
		return grantdeck.GrantDeckSetCardCountsBoundary(grantDeckID, nil)
	})
	return state
}

func (d deckTest) loadGrantDeckStatus(t *testing.T, ctx context.Context, publicID uuid.UUID) grantdeck.Status {
	t.Helper()
	state, _ := loadGrantDeckState(t, ctx, d, publicID, grantdeck.GrantDeckPublishBoundary)
	return state.Status
}

// 名前の変更の境界で読んだ今の名前と、名前のイベントの位置
func (d deckTest) loadGrantDeckName(t *testing.T, ctx context.Context, publicID uuid.UUID, nameValue string) (grantdeck.GrantDeckRenameState, int64) {
	t.Helper()
	name, err := grantdeck.NewName(nameValue)
	require.NoError(t, err)
	return loadGrantDeckState(t, ctx, d, publicID, func(grantDeckID grantdeck.ID) domain.Boundary[grantdeck.GrantDeckRenameState] {
		return grantdeck.GrantDeckRenameBoundary(grantDeckID, name)
	})
}

// first を 3 枚・second を 2 枚（合計 5 枚）入れて公開したNPC のデッキ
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

// コマンドと同じく、コマンドの境界で読んで、状態と画面の revision と比べる位置を返す
func loadNPCDeckState[S any](t *testing.T, ctx context.Context, d deckTest, publicID uuid.UUID, boundaryOf func(npcdeck.ID) domain.Boundary[S]) (S, int64) {
	t.Helper()
	b := boundaryOf(d.npcDeckID(t, ctx, publicID))
	loaded, err := d.store.Load(ctx, b.Tags()...)
	require.NoError(t, err)
	state, err := b.Evolve(loaded)
	require.NoError(t, err)
	return state, b.Position(loaded)
}

func (d deckTest) loadNPCDeckCards(t *testing.T, ctx context.Context, publicID uuid.UUID) npcdeck.NPCDeckSetCardCountsState {
	t.Helper()
	state, _ := loadNPCDeckState(t, ctx, d, publicID, func(npcDeckID npcdeck.ID) domain.Boundary[npcdeck.NPCDeckSetCardCountsState] {
		return npcdeck.NPCDeckSetCardCountsBoundary(npcDeckID, nil)
	})
	return state
}

func (d deckTest) loadNPCDeckStatus(t *testing.T, ctx context.Context, publicID uuid.UUID) npcdeck.Status {
	t.Helper()
	state, _ := loadNPCDeckState(t, ctx, d, publicID, npcdeck.NPCDeckPublishBoundary)
	return state.Status
}

// 名前の変更の境界で読んだ今の名前と、名前のイベントの位置
func (d deckTest) loadNPCDeckName(t *testing.T, ctx context.Context, publicID uuid.UUID, nameValue string) (npcdeck.NPCDeckRenameState, int64) {
	t.Helper()
	name, err := npcdeck.NewName(nameValue)
	require.NoError(t, err)
	return loadNPCDeckState(t, ctx, d, publicID, func(npcDeckID npcdeck.ID) domain.Boundary[npcdeck.NPCDeckRenameState] {
		return npcdeck.NPCDeckRenameBoundary(npcDeckID, name)
	})
}
