package command_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domaindef"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/eventstore"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/identifier"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb/rdbtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/authentication"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/command"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/input"
)

func TestCardHandler_RegisterSavesTheCardOfTheKindWithDefaults(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	handler, store := newCardHandler(t, ctx)

	creature, err := handler.RegisterCreature(ctx, uniqueCardName())
	require.NoError(t, err)
	item, err := handler.RegisterItem(ctx, uniqueCardName())
	require.NoError(t, err)
	spell, err := handler.RegisterSpell(ctx, uniqueCardName())
	require.NoError(t, err)

	require.Equal(t, loadCardPosition(t, ctx, store, creature.ID), creature.Revision)
	require.Equal(t, []string{"neutral"}, creature.Elements)
	require.Equal(t, card.DefaultAttack.Int(), creature.Attack)
	require.Equal(t, card.DefaultItemCategory.String(), item.Category)
	require.Equal(t, command.SpellEffect{}, spell.Effect)
	require.IsType(t, card.CreatureSpec{}, loadCard(t, ctx, store, creature.ID).Spec)
	require.IsType(t, card.ItemSpec{}, loadCard(t, ctx, store, item.ID).Spec)
	require.IsType(t, card.SpellSpec{}, loadCard(t, ctx, store, spell.ID).Spec)
}

// 名前は種類をまたいで一意で、正規化した名前で比べる
func TestCardHandler_RegisterRejectsNameInUseAcrossKinds(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	handler, _ := newCardHandler(t, ctx)
	name := uniqueCardName()
	_, err := handler.RegisterCreature(ctx, name)
	require.NoError(t, err)

	_, registerErr := handler.RegisterItem(ctx, strings.ToUpper(name))

	require.ErrorIs(t, registerErr, command.ErrCardNameAlreadyInUse)
}

func TestCardHandler_RegisterRejectsInvalidName(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  []input.Error
	}{
		{name: "blank", value: " ", want: []input.Error{&input.Required{Field: "name"}}},
		{name: "too_long", value: strings.Repeat("あ", card.MaxNameLength+1), want: []input.Error{&input.TooLong{Field: "name", Max: card.MaxNameLength}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := operatorContext(t, rdbtest.Tx(t))
			handler, _ := newCardHandler(t, ctx)

			_, err := handler.RegisterSpell(ctx, tt.value)

			invalid, ok := input.AsErrors(err)
			require.True(t, ok)
			require.Equal(t, tt.want, []input.Error(invalid))
		})
	}
}

func TestCardHandler_RejectsWithoutOperator(t *testing.T) {
	ctx := rdbtest.Tx(t)
	handler, _ := newCardHandler(t, ctx)

	_, registerErr := handler.RegisterCreature(ctx, uniqueCardName())
	_, publishErr := handler.Publish(ctx, uuid.New(), 1)

	require.ErrorIs(t, registerErr, command.ErrNotOperator)
	require.ErrorIs(t, publishErr, command.ErrNotOperator)
}

// revision はカードのタグの最後のイベントの位置で、書くたびに大きくなり、変わらない操作では進まない
func TestCardHandler_PublishAndRetireAdvanceTheRevision(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	handler, store := newCardHandler(t, ctx)
	registered, err := handler.RegisterCreature(ctx, uniqueCardName())
	require.NoError(t, err)

	published, err := handler.Publish(ctx, registered.ID, registered.Revision)
	require.NoError(t, err)
	publishedPosition := loadCardPosition(t, ctx, store, registered.ID)
	again, err := handler.Publish(ctx, registered.ID, published.Revision)
	require.NoError(t, err)
	retired, err := handler.Retire(ctx, registered.ID, again.Revision)
	require.NoError(t, err)

	require.Equal(t, command.ChangedCard{ID: registered.ID, Revision: publishedPosition}, published)
	require.Greater(t, published.Revision, registered.Revision)
	require.Equal(t, published, again)
	require.Equal(t, loadCardPosition(t, ctx, store, registered.ID), retired.Revision)
	require.Greater(t, retired.Revision, published.Revision)
	require.Equal(t, card.StatusRetired, loadCard(t, ctx, store, registered.ID).Status)
}

// 変わらない操作でも、画面が見ていた revision が古ければ知らせる
func TestCardHandler_RejectsStaleRevision(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	handler, _ := newCardHandler(t, ctx)
	registered, err := handler.RegisterItem(ctx, uniqueCardName())
	require.NoError(t, err)
	_, changeErr := handler.ChangeCost(ctx, registered.ID, registered.Revision, 30)
	require.NoError(t, changeErr)

	_, staleErr := handler.ChangeCost(ctx, registered.ID, registered.Revision, 30)

	require.ErrorIs(t, staleErr, command.ErrRevisionConflict)
}

// 同じ revision を見た 2 つの操作が同時に来ると、後の保存はタグの版の衝突で断られ、やり直さない
func TestCardHandler_ConcurrentChangesFromTheSameRevisionLetOnlyOneThrough(t *testing.T) {
	db, _ := rdbtest.NewDatabase(t)
	ctx := operatorContext(t, rdb.WithDB(t.Context(), db))
	handler, _ := newCardHandler(t, ctx)
	registered, err := handler.RegisterCreature(ctx, uniqueCardName())
	require.NoError(t, err)

	const changes = 2
	errs := make([]error, changes)
	var wg sync.WaitGroup
	for i := range changes {
		wg.Go(func() {
			_, errs[i] = handler.ChangeCost(ctx, registered.ID, registered.Revision, 20+i)
		})
	}
	wg.Wait()

	succeeded := 0
	for _, err := range errs {
		if err == nil {
			succeeded++
			continue
		}
		require.ErrorIs(t, err, command.ErrRevisionConflict)
	}
	require.Equal(t, 1, succeeded)
}

func TestCardHandler_RejectsUnknownCard(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	handler, _ := newCardHandler(t, ctx)

	_, err := handler.Retire(ctx, uuid.New(), 1)

	require.ErrorIs(t, err, command.ErrCardNotFound)
}

// 種類だけの操作を違う種類のカードにすると、見つからない扱いにする（準備中でなくても、準備中でないことは伝えない）
func TestCardHandler_RejectsOtherKindAsNotFound(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	handler, _ := newCardHandler(t, ctx)
	item, err := handler.RegisterItem(ctx, uniqueCardName())
	require.NoError(t, err)
	spell, err := handler.RegisterSpell(ctx, uniqueCardName())
	require.NoError(t, err)
	creature, err := handler.RegisterCreature(ctx, uniqueCardName())
	require.NoError(t, err)
	published, err := handler.Publish(ctx, creature.ID, creature.Revision)
	require.NoError(t, err)

	_, notCreature := handler.ChangeCreatureStats(ctx, item.ID, item.Revision, 30, 50)
	_, notItem := handler.ChangeItemCategory(ctx, spell.ID, spell.Revision, "armor")
	_, notSpell := handler.ChangeSpellEffect(ctx, creature.ID, published.Revision, command.SpellEffect{DrawCards: &command.SpellDrawCards{Count: 1}})

	require.ErrorIs(t, notCreature, command.ErrCardNotFound)
	require.ErrorIs(t, notItem, command.ErrCardNotFound)
	require.ErrorIs(t, notSpell, command.ErrCardNotFound)
}

func TestCardHandler_RejectsStatusAndSpecErrors(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	handler, _ := newCardHandler(t, ctx)
	draft, err := handler.RegisterCreature(ctx, uniqueCardName())
	require.NoError(t, err)
	spell, err := handler.RegisterSpell(ctx, uniqueCardName())
	require.NoError(t, err)
	item, err := handler.RegisterItem(ctx, uniqueCardName())
	require.NoError(t, err)
	published, err := handler.Publish(ctx, item.ID, item.Revision)
	require.NoError(t, err)

	_, retireDraft := handler.Retire(ctx, draft.ID, draft.Revision)
	_, publishSpell := handler.Publish(ctx, spell.ID, spell.Revision)
	_, changePublished := handler.ChangeRarity(ctx, item.ID, published.Revision, "rare")

	require.ErrorIs(t, retireDraft, command.ErrInvalidCardStatusTransition)
	require.ErrorIs(t, publishSpell, command.ErrSpellEffectRequired)
	require.ErrorIs(t, changePublished, command.ErrCardNotDraft)
}

func TestCardHandler_ChangesTheSpecOfEachKind(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	handler, store := newCardHandler(t, ctx)
	creature, err := handler.RegisterCreature(ctx, uniqueCardName())
	require.NoError(t, err)
	item, err := handler.RegisterItem(ctx, uniqueCardName())
	require.NoError(t, err)
	spell, err := handler.RegisterSpell(ctx, uniqueCardName())
	require.NoError(t, err)

	elementsChanged, err := handler.ChangeCreatureElements(ctx, creature.ID, creature.Revision, []string{"water", "fire"})
	require.NoError(t, err)
	statsChanged, err := handler.ChangeCreatureStats(ctx, creature.ID, elementsChanged.Revision, 30, 40)
	require.NoError(t, err)
	itemRestrictionsChanged, err := handler.ChangeCreatureItemRestrictions(ctx, creature.ID, statsChanged.Revision, []string{"scroll"})
	require.NoError(t, err)
	placementRestrictionsChanged, err := handler.ChangeCreaturePlacementRestrictions(ctx, creature.ID, itemRestrictionsChanged.Revision, []string{"wind"})
	require.NoError(t, err)
	_, creatureEffectsErr := handler.ChangeCreatureEffects(ctx, creature.ID, placementRestrictionsChanged.Revision, []command.Effect{{Kind: command.EffectForbidInvasion}})
	require.NoError(t, creatureEffectsErr)
	categoryChanged, err := handler.ChangeItemCategory(ctx, item.ID, item.Revision, "armor")
	require.NoError(t, err)
	_, itemEffectsErr := handler.ChangeItemEffects(ctx, item.ID, categoryChanged.Revision, []command.Effect{{Kind: command.EffectHitPointsModifier, Value: new(20)}})
	require.NoError(t, itemEffectsErr)
	_, spellEffectErr := handler.ChangeSpellEffect(ctx, spell.ID, spell.Revision, command.SpellEffect{Damage: &command.SpellDamage{Amount: 30}})
	require.NoError(t, spellEffectErr)

	creatureSpec := loadCard(t, ctx, store, creature.ID).Spec.(card.CreatureSpec)
	require.Equal(t, []string{"fire", "water"}, creatureSpec.Elements.Strings())
	require.Equal(t, 30, creatureSpec.Attack.Int())
	require.Equal(t, 40, creatureSpec.HitPoints.Int())
	require.Equal(t, []string{"scroll"}, creatureSpec.ItemRestrictions.Strings())
	require.Equal(t, []string{"wind"}, creatureSpec.PlacementRestrictions.Strings())
	require.Len(t, creatureSpec.Effects, 1)
	itemSpec := loadCard(t, ctx, store, item.ID).Spec.(card.ItemSpec)
	require.Equal(t, card.ItemCategoryArmor, itemSpec.Category)
	require.Len(t, itemSpec.Effects, 1)
	require.False(t, loadCard(t, ctx, store, spell.ID).Spec.(card.SpellSpec).Effect.IsNone())
}

func TestCardHandler_RejectsInvalidSpecInput(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	handler, _ := newCardHandler(t, ctx)
	creature, err := handler.RegisterCreature(ctx, uniqueCardName())
	require.NoError(t, err)
	tests := []struct {
		name   string
		change func() error
		want   []input.Error
	}{
		{
			name: "negative_cost",
			change: func() error {
				_, err := handler.ChangeCost(ctx, creature.ID, creature.Revision, -1)
				return err
			},
			want: []input.Error{&input.TooSmall{Field: "cost", Min: 0}},
		},
		{
			name: "empty_elements",
			change: func() error {
				_, err := handler.ChangeCreatureElements(ctx, creature.ID, creature.Revision, nil)
				return err
			},
			want: []input.Error{&input.Required{Field: "elements"}},
		},
		{
			name: "stats_below_minimum",
			change: func() error {
				_, err := handler.ChangeCreatureStats(ctx, creature.ID, creature.Revision, -1, 0)
				return err
			},
			want: []input.Error{&input.TooSmall{Field: "attack", Min: 0}, &input.TooSmall{Field: "hitPoints", Min: 1}},
		},
		{
			name: "effect_not_allowed_for_creatures",
			change: func() error {
				_, err := handler.ChangeCreatureEffects(ctx, creature.ID, creature.Revision, []command.Effect{{Kind: command.EffectStrikeFirst}, {Kind: command.EffectNullifyOpponentTerrainEffect}})
				return err
			},
			want: []input.Error{&input.InvalidFormat{Field: "effects.1"}},
		},
		{
			name: "strike_first_with_strike_last",
			change: func() error {
				_, err := handler.ChangeCreatureEffects(ctx, creature.ID, creature.Revision, []command.Effect{{Kind: command.EffectStrikeFirst}, {Kind: command.EffectStrikeLast}})
				return err
			},
			want: []input.Error{&input.InvalidFormat{Field: "effects"}},
		},
		{
			name: "spell_value_below_minimum",
			change: func() error {
				_, err := handler.ChangeSpellEffect(ctx, creature.ID, creature.Revision, command.SpellEffect{FixedDice: &command.SpellFixedDice{Value: 0, Turns: 0}})
				return err
			},
			want: []input.Error{&input.TooSmall{Field: "effect.fixedDice.value", Min: 1}, &input.TooSmall{Field: "effect.fixedDice.turns", Min: 1}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			invalid, ok := input.AsErrors(tt.change())

			require.True(t, ok)
			require.Equal(t, tt.want, []input.Error(invalid))
		})
	}
}

func TestCardHandler_RejectsItemEffectsNotAllowedInTheCategory(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	handler, _ := newCardHandler(t, ctx)
	item, err := handler.RegisterItem(ctx, uniqueCardName())
	require.NoError(t, err)

	_, changeErr := handler.ChangeItemEffects(ctx, item.ID, item.Revision, []command.Effect{{Kind: command.EffectHitPointsModifier, Value: new(20)}})

	require.ErrorIs(t, changeErr, command.ErrItemEffectNotAllowed)
}

func newCardHandler(t *testing.T, ctx context.Context) (*command.CardHandler, domain.EventStore) {
	t.Helper()
	registry, err := domaindef.Load(ctx)
	require.NoError(t, err)
	store, err := eventstore.New(registry, card.Types())
	require.NoError(t, err)
	return command.NewCardHandler(store, identifier.New(registry, card.NewID), time.Now), store
}

// 操作した人は記録に残るだけなので、オペレーターを登録しておかなくてよい
func operatorContext(t *testing.T, ctx context.Context) context.Context {
	t.Helper()
	operatorID, err := operator.NewID(1)
	require.NoError(t, err)
	return authentication.WithOperator(ctx, operatorID)
}

func loadCard(t *testing.T, ctx context.Context, store domain.EventStore, publicID uuid.UUID) card.Card {
	t.Helper()
	registry, err := domaindef.Load(ctx)
	require.NoError(t, err)
	cardID, err := identifier.New(registry, card.NewID).Resolve(ctx, publicID)
	require.NoError(t, err)
	loaded, err := store.Load(ctx, card.CardTag(cardID))
	require.NoError(t, err)
	state, err := card.EvolveCard(card.CardInitialState(cardID), loaded)
	require.NoError(t, err)
	registered, ok := state.(card.Card)
	require.True(t, ok)
	return registered
}

// 画面の revision になる、カードのタグの最後のイベントの位置
func loadCardPosition(t *testing.T, ctx context.Context, store domain.EventStore, publicID uuid.UUID) int64 {
	t.Helper()
	cardID := loadCard(t, ctx, store, publicID).ID
	loaded, err := store.Load(ctx, card.CardTag(cardID))
	require.NoError(t, err)
	require.NotEmpty(t, loaded)
	return loaded[len(loaded)-1].Position
}

// 共有の core_test で同時に動くほかのテストと名前のタグが重ならないよう、毎回変える
func uniqueCardName() string {
	return uuid.NewString()
}
