package command_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/gamerule"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/starterset"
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
	store := newMasterStore(t, registry)
	rules := gamerule.DefaultMatchSpec()
	rules.TotalCardCount, err = card.NewDeckTotalCount(5)
	require.NoError(t, err)
	rules.MaxCardDuplicates, err = card.NewMaxDeckQuantity(3)
	require.NoError(t, err)
	getRules := registerGameRule(t, ctx, registry, store, rules)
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

// 参照する側の公開は、参照先のイベントも読むので、すべてのマスタの種類を読める形にする
func newMasterStore(t *testing.T, registry *domaindef.Registry) domain.EventStore {
	t.Helper()
	store, err := eventstore.New(
		registry, gamerule.Types(), card.Types(), presetdeck.Types(), npcdeck.Types(),
		board.Types(), npcmindset.Types(), npcavatar.Types(), starterset.Types(),
	)
	require.NoError(t, err)
	return store
}

// 公開は選ばれているルールを自分でも読むので、決まりを変えたルールを実際に登録しておく
func registerGameRule(
	t *testing.T, ctx context.Context, registry *domaindef.Registry, store domain.EventStore, spec gamerule.MatchSpec,
) command.GetGameRuleFunc {
	t.Helper()
	gameRules := identifier.New(registry, gamerule.NewID)
	registered, err := command.NewGameRuleHandler(store, gameRules, time.Now).Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	gameRuleID, err := gameRules.Resolve(ctx, registered.ID)
	require.NoError(t, err)
	change := gamerule.ChangeMatchSpecCommand{GameRuleID: gameRuleID, Spec: spec}
	_, changeErr := domain.ExecuteOnce(ctx, store, change, time.Now())
	require.NoError(t, changeErr)
	return func(context.Context) (gamerule.ID, gamerule.MatchSpec, error) { return gameRuleID, spec, nil }
}

// 参照する側の公開が見る、使用可否と公開したことがあるか
func loadPublishReference[I any](
	t *testing.T, ctx context.Context, store domain.EventStore, id I,
	tags func(I) []domain.Tag, evolve func(I, []domain.RecordedEvent) (master.PublishReference, error),
) master.PublishReference {
	t.Helper()
	loaded, err := store.Load(ctx, tags(id)...)
	require.NoError(t, err)
	reference, err := evolve(id, loaded)
	require.NoError(t, err)
	return reference
}

func requireNotPublishable(t *testing.T, err error, want ...command.PublishProblem) {
	t.Helper()
	var refused *command.NotPublishableError
	require.ErrorAs(t, err, &refused)
	require.Equal(t, want, refused.Problems)
}

// 公開したクリーチャーを n 枚作り、公開 ID を返す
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

func (d deckTest) makeCardUnavailable(t *testing.T, ctx context.Context, publicID uuid.UUID) {
	t.Helper()
	_, err := d.cards.ChangeAvailability(ctx, publicID, d.cardPosition(t, ctx, publicID), "unavailable")
	require.NoError(t, err)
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

// 中身を最後に変えたときの位置（公開では進まない）
func (d deckTest) loadPresetDeckCardsPosition(t *testing.T, ctx context.Context, publicID uuid.UUID) int64 {
	t.Helper()
	command := presetdeck.SetCardCountsCommand{PresetDeckID: d.presetDeckID(t, ctx, publicID)}
	_, position := loadPresetDeckState(t, ctx, d, command)
	return position
}

func (d deckTest) loadPresetDeckReference(t *testing.T, ctx context.Context, publicID uuid.UUID) master.PublishReference {
	t.Helper()
	presetDeckID := d.presetDeckID(t, ctx, publicID)
	return loadPublishReference(t, ctx, d.store, presetDeckID, presetdeck.PublishReferenceTags, presetdeck.EvolvePublishReference)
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

// 中身を最後に変えたときの位置（公開では進まない）
func (d deckTest) loadNPCDeckCardsPosition(t *testing.T, ctx context.Context, publicID uuid.UUID) int64 {
	t.Helper()
	command := npcdeck.SetCardCountsCommand{NPCDeckID: d.npcDeckID(t, ctx, publicID)}
	_, position := loadNPCDeckState(t, ctx, d, command)
	return position
}

func (d deckTest) loadNPCDeckReference(t *testing.T, ctx context.Context, publicID uuid.UUID) master.PublishReference {
	t.Helper()
	npcDeckID := d.npcDeckID(t, ctx, publicID)
	return loadPublishReference(t, ctx, d.store, npcDeckID, npcdeck.PublishReferenceTags, npcdeck.EvolvePublishReference)
}

// 名前の変更のコマンドで読んだ今の名前と、名前のイベントの位置
func (d deckTest) loadNPCDeckName(t *testing.T, ctx context.Context, publicID uuid.UUID, nameValue string) (npcdeck.RenameState, int64) {
	t.Helper()
	name, err := npcdeck.NewName(nameValue)
	require.NoError(t, err)
	return loadNPCDeckState(t, ctx, d, npcdeck.RenameCommand{NPCDeckID: d.npcDeckID(t, ctx, publicID), Name: name})
}
