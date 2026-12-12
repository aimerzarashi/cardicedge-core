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

	// revision は名前の登録（カードのイベントと同じ保存の最後）の位置。画面は名前まで投影されるのを待つ
	require.Greater(t, creature.Revision, loadCardPosition(t, ctx, store, creature.ID))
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

// revision は保存した最後のイベントの位置で、書くたびに大きくなり、変わらない操作では進まない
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
	require.Equal(t, card.StatusRetired, loadCardStatus(t, ctx, store, registered.ID))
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

// 同じ revision を見た 2 つの操作が同時に来ると、後の操作は保存の衝突で読み直し、先の変更を見て断る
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

// 比べるのは操作が読む境界だけなので、名前の変更は性能の変更の revision を古くしない（逆も同じ）
func TestCardHandler_ChangesOnOtherBoundariesDoNotMakeTheRevisionStale(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	handler, _ := newCardHandler(t, ctx)
	registered, err := handler.RegisterCreature(ctx, uniqueCardName())
	require.NoError(t, err)

	_, renameErr := handler.Rename(ctx, registered.ID, registered.Revision, uniqueCardName())
	require.NoError(t, renameErr)
	costChanged, costErr := handler.ChangeCost(ctx, registered.ID, registered.Revision, 30)
	require.NoError(t, costErr)
	_, renameAgainErr := handler.Rename(ctx, registered.ID, costChanged.Revision, uniqueCardName())

	require.NoError(t, renameAgainErr)
}

func TestCardHandler_RenameChangesTheNameInTheRoster(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	handler, store := newCardHandler(t, ctx)
	registered, err := handler.RegisterSpell(ctx, uniqueCardName())
	require.NoError(t, err)
	name := uniqueCardName()

	renamed, err := handler.Rename(ctx, registered.ID, registered.Revision, name)

	require.NoError(t, err)
	require.Greater(t, renamed.Revision, registered.Revision)
	cardID := loadCard(t, ctx, store, registered.ID).ID
	require.Equal(t, name, loadCardName(t, ctx, store, cardID, name).Current.String())
	// 前の名前は手放され、ほかのカードが使える
	_, reuseErr := handler.RegisterItem(ctx, registered.Name)
	require.NoError(t, reuseErr)
}

// 同じ名前への変更はイベントを作らず、revision もそのまま
func TestCardHandler_RenameToTheSameNameKeepsTheRevision(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	handler, _ := newCardHandler(t, ctx)
	registered, err := handler.RegisterItem(ctx, uniqueCardName())
	require.NoError(t, err)

	renamed, err := handler.Rename(ctx, registered.ID, registered.Revision, registered.Name)

	require.NoError(t, err)
	require.Equal(t, command.ChangedCard{ID: registered.ID, Revision: registered.Revision}, renamed)
}

func TestCardHandler_RenameRejectsNameInUse(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	handler, _ := newCardHandler(t, ctx)
	other, err := handler.RegisterCreature(ctx, uniqueCardName())
	require.NoError(t, err)
	registered, err := handler.RegisterItem(ctx, uniqueCardName())
	require.NoError(t, err)

	_, renameErr := handler.Rename(ctx, registered.ID, registered.Revision, strings.ToUpper(other.Name))

	require.ErrorIs(t, renameErr, command.ErrCardNameAlreadyInUse)
}

// 画面が見た後に、ほかの人がこのカードの名前を変えていれば断る
func TestCardHandler_RenameRejectsStaleRevision(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	handler, _ := newCardHandler(t, ctx)
	registered, err := handler.RegisterCreature(ctx, uniqueCardName())
	require.NoError(t, err)
	_, renameErr := handler.Rename(ctx, registered.ID, registered.Revision, uniqueCardName())
	require.NoError(t, renameErr)

	_, staleErr := handler.Rename(ctx, registered.ID, registered.Revision, uniqueCardName())

	require.ErrorIs(t, staleErr, command.ErrRevisionConflict)
}

// 新しい名前のタグにはほかのカードのイベントも載るが、比べるのはこのカードの名前のイベントだけなので、ほかのカードの名前の操作では断らない
func TestCardHandler_RenameIgnoresNameChangesOfOtherCards(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	handler, _ := newCardHandler(t, ctx)
	registered, err := handler.RegisterCreature(ctx, uniqueCardName())
	require.NoError(t, err)
	other, err := handler.RegisterItem(ctx, uniqueCardName())
	require.NoError(t, err)
	_, otherErr := handler.Rename(ctx, other.ID, other.Revision, uniqueCardName())
	require.NoError(t, otherErr)

	_, renameErr := handler.Rename(ctx, registered.ID, registered.Revision, uniqueCardName())

	require.NoError(t, renameErr)
}

// 違うカード・違う名前の操作は、書くタグが重ならないので、同時に来てもどれも通る
func TestCardHandler_ConcurrentNameOperationsOnDifferentCardsAllGoThrough(t *testing.T) {
	db, _ := rdbtest.NewDatabase(t)
	ctx := operatorContext(t, rdb.WithDB(t.Context(), db))
	handler, _ := newCardHandler(t, ctx)
	registered, err := handler.RegisterCreature(ctx, uniqueCardName())
	require.NoError(t, err)

	errs := make([]error, 3)
	var wg sync.WaitGroup
	wg.Go(func() {
		_, errs[0] = handler.Rename(ctx, registered.ID, registered.Revision, uniqueCardName())
	})
	wg.Go(func() {
		_, errs[1] = handler.RegisterItem(ctx, uniqueCardName())
	})
	wg.Go(func() {
		_, errs[2] = handler.RegisterSpell(ctx, uniqueCardName())
	})
	wg.Wait()

	for _, err := range errs {
		require.NoError(t, err)
	}
}

// 同じ revision を見て同じカードの名前を同時に変えると、カードの名前のタグで衝突し、後の操作は読み直して先の変更を見て断る
func TestCardHandler_ConcurrentRenamesOfTheSameCardLetOnlyOneThrough(t *testing.T) {
	db, _ := rdbtest.NewDatabase(t)
	ctx := operatorContext(t, rdb.WithDB(t.Context(), db))
	handler, _ := newCardHandler(t, ctx)
	registered, err := handler.RegisterCreature(ctx, uniqueCardName())
	require.NoError(t, err)

	const renames = 2
	errs := make([]error, renames)
	var wg sync.WaitGroup
	for i := range renames {
		wg.Go(func() {
			_, errs[i] = handler.Rename(ctx, registered.ID, registered.Revision, uniqueCardName())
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

// 同じ名前への変更と登録が同時に来ると、新しい名前のタグで衝突し、後の操作は読み直して名前が使われているのを見て断る
func TestCardHandler_ConcurrentRenameAndRegisterOfTheSameNameLetOnlyOneThrough(t *testing.T) {
	db, _ := rdbtest.NewDatabase(t)
	ctx := operatorContext(t, rdb.WithDB(t.Context(), db))
	handler, _ := newCardHandler(t, ctx)
	registered, err := handler.RegisterCreature(ctx, uniqueCardName())
	require.NoError(t, err)
	name := uniqueCardName()

	errs := make([]error, 2)
	var wg sync.WaitGroup
	wg.Go(func() {
		_, errs[0] = handler.Rename(ctx, registered.ID, registered.Revision, name)
	})
	wg.Go(func() {
		_, errs[1] = handler.RegisterItem(ctx, name)
	})
	wg.Wait()

	succeeded := 0
	for _, err := range errs {
		if err == nil {
			succeeded++
			continue
		}
		require.ErrorIs(t, err, command.ErrCardNameAlreadyInUse)
	}
	require.Equal(t, 1, succeeded)
}

func TestCardHandler_RenameRejectsInvalidName(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	handler, _ := newCardHandler(t, ctx)

	_, err := handler.Rename(ctx, uuid.New(), 1, " ")

	invalid, ok := input.AsErrors(err)
	require.True(t, ok)
	require.Equal(t, []input.Error{&input.Required{Field: "name"}}, []input.Error(invalid))
}

func TestCardHandler_RenameRejectsUnknownCard(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	handler, _ := newCardHandler(t, ctx)

	_, err := handler.Rename(ctx, uuid.New(), 1, uniqueCardName())

	require.ErrorIs(t, err, command.ErrCardNotFound)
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

func TestCardHandler_RejectsRetiringDraft(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	handler, _ := newCardHandler(t, ctx)
	draft, err := handler.RegisterCreature(ctx, uniqueCardName())
	require.NoError(t, err)

	_, retireDraft := handler.Retire(ctx, draft.ID, draft.Revision)

	require.ErrorIs(t, retireDraft, command.ErrInvalidCardStatusTransition)
}

// 効果の無いスペルも公開でき、公開した後に効果を外せる（効果が要るかは使うときに確かめる。2026-12-11 オーナー。core#223）
func TestCardHandler_PublishesSpellWithoutEffectAndRemovesTheEffectAfterPublishing(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	handler, store := newCardHandler(t, ctx)
	spell, err := handler.RegisterSpell(ctx, uniqueCardName())
	require.NoError(t, err)
	effective, err := handler.ChangeSpellEffect(ctx, spell.ID, spell.Revision, command.SpellEffect{DrawCards: &command.SpellDrawCards{Count: 1}})
	require.NoError(t, err)
	other, err := handler.RegisterSpell(ctx, uniqueCardName())
	require.NoError(t, err)

	_, publishWithoutEffect := handler.Publish(ctx, other.ID, other.Revision)
	published, publishErr := handler.Publish(ctx, effective.ID, effective.Revision)
	require.NoError(t, publishErr)
	_, removeErr := handler.ChangeSpellEffect(ctx, spell.ID, published.Revision, command.SpellEffect{})

	require.NoError(t, publishWithoutEffect)
	require.NoError(t, removeErr)
	require.Equal(t, card.StatusPublished, loadCardStatus(t, ctx, store, other.ID))
}

// 公開（ライフサイクルの状態）と性能の変更は別の境界なので、互いの書き込みで画面の revision を古くしない
func TestCardHandler_SpecAndLifecycleDoNotConflict(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	handler, _ := newCardHandler(t, ctx)
	registered, err := handler.RegisterItem(ctx, uniqueCardName())
	require.NoError(t, err)

	_, publishErr := handler.Publish(ctx, registered.ID, registered.Revision)
	_, changeErr := handler.ChangeCost(ctx, registered.ID, registered.Revision, 30)

	require.NoError(t, publishErr)
	require.NoError(t, changeErr)
}

// 性能はどの状態でも変えられる（公開した後に直せるようにする。core#223）
func TestCardHandler_ChangesSpecOfPublishedCard(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	handler, _ := newCardHandler(t, ctx)
	item, err := handler.RegisterItem(ctx, uniqueCardName())
	require.NoError(t, err)
	published, err := handler.Publish(ctx, item.ID, item.Revision)
	require.NoError(t, err)

	changed, err := handler.ChangeRarity(ctx, item.ID, published.Revision, "rare")

	require.NoError(t, err)
	require.Greater(t, changed.Revision, published.Revision)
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

func resolveCardID(t *testing.T, ctx context.Context, publicID uuid.UUID) card.ID {
	t.Helper()
	registry, err := domaindef.Load(ctx)
	require.NoError(t, err)
	cardID, err := identifier.New(registry, card.NewID).Resolve(ctx, publicID)
	require.NoError(t, err)
	return cardID
}

// コマンドと同じく、性能のタグで読む
func loadCard(t *testing.T, ctx context.Context, store domain.EventStore, publicID uuid.UUID) card.Card {
	t.Helper()
	cardID := resolveCardID(t, ctx, publicID)
	loaded, err := store.Load(ctx, card.CardSpecTag(cardID))
	require.NoError(t, err)
	state, err := card.EvolveCard(card.CardSpecInitialState(cardID), loaded)
	require.NoError(t, err)
	registered, ok := state.(card.Card)
	require.True(t, ok)
	return registered
}

// コマンドと同じく、ライフサイクルの状態のタグで読む
func loadCardStatus(t *testing.T, ctx context.Context, store domain.EventStore, publicID uuid.UUID) card.Status {
	t.Helper()
	cardID := resolveCardID(t, ctx, publicID)
	loaded, err := store.Load(ctx, card.CardLifecycleTag(cardID))
	require.NoError(t, err)
	state, err := card.EvolveCardLifecycle(card.CardLifecycleInitialState(cardID), loaded)
	require.NoError(t, err)
	lifecycle, ok := state.(card.CardLifecycle)
	require.True(t, ok)
	return lifecycle.Status
}

// 画面の revision になる、性能・ライフサイクルの状態のタグの最後のイベントの位置
func loadCardPosition(t *testing.T, ctx context.Context, store domain.EventStore, publicID uuid.UUID) int64 {
	t.Helper()
	cardID := resolveCardID(t, ctx, publicID)
	loaded, err := store.Load(ctx, card.CardSpecTag(cardID), card.CardLifecycleTag(cardID))
	require.NoError(t, err)
	require.NotEmpty(t, loaded)
	return loaded[len(loaded)-1].Position
}

// 共有の core_test で同時に動くほかのテストと名前のタグが重ならないよう、毎回変える
func uniqueCardName() string {
	return uuid.NewString()
}

// コマンドと同じく、カードの名前のタグと 1 つの名前のタグで名簿を読む
func loadCardName(t *testing.T, ctx context.Context, store domain.EventStore, cardID card.ID, nameValue string) card.CardNameState {
	t.Helper()
	name, err := card.NewName(nameValue)
	require.NoError(t, err)
	loaded, err := store.Load(ctx, card.CardNameOwnerTag(cardID), card.CardNameTag(name))
	require.NoError(t, err)
	state, err := card.EvolveCardName(cardID, name, loaded)
	require.NoError(t, err)
	return state
}
