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
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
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

	// revision は名前も持つ登録のイベントの位置
	require.Equal(t, creature.Revision, loadCardPosition(t, ctx, store, creature.ID))
	require.Equal(t, []string{"neutral"}, creature.Elements)
	require.Equal(t, card.DefaultAttack.Int(), creature.Attack)
	require.Equal(t, card.DefaultItemCategory.String(), item.Category)
	require.Equal(t, command.SpellEffect{}, spell.Effect)
	require.True(t, loadCardState(t, ctx, store, card.ChangeCreatureStatsCommand{CardID: resolveCardID(t, ctx, creature.ID)}).Creature)
	require.True(t, loadCardState(t, ctx, store, card.ChangeItemEffectsCommand{CardID: resolveCardID(t, ctx, item.ID)}).Item)
	require.True(t, loadCardState(t, ctx, store, card.ChangeSpellEffectCommand{CardID: resolveCardID(t, ctx, spell.ID)}).Spell)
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

// revision は保存した最後のイベントの位置。公開は中身が同じでも Snapshot を出すので進み、同じ使用可否への変更では進まない
func TestCardHandler_PublishAndAvailabilityAdvanceTheRevision(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	handler, store := newCardHandler(t, ctx)
	registered, err := handler.RegisterCreature(ctx, uniqueCardName())
	require.NoError(t, err)

	published, err := handler.Publish(ctx, registered.ID, registered.Revision)
	require.NoError(t, err)
	publishedPosition := loadCardPosition(t, ctx, store, registered.ID)
	again, err := handler.Publish(ctx, registered.ID, published.Revision)
	require.NoError(t, err)
	unavailable, err := handler.ChangeAvailability(ctx, registered.ID, again.Revision, "unavailable")
	require.NoError(t, err)
	same, err := handler.ChangeAvailability(ctx, registered.ID, unavailable.Revision, "unavailable")
	require.NoError(t, err)

	require.Equal(t, command.ChangedCard{ID: registered.ID, Revision: publishedPosition}, published)
	require.Greater(t, published.Revision, registered.Revision)
	require.Greater(t, again.Revision, published.Revision)
	require.Greater(t, unavailable.Revision, again.Revision)
	require.Equal(t, unavailable, same)
	require.Equal(t, master.PublishReference{Published: true}, loadCardReference(t, ctx, store, registered.ID))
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
	cardName, err := card.NewName(name)
	require.NoError(t, err)
	rename := card.RenameCommand{CardID: resolveCardID(t, ctx, registered.ID), Name: cardName}
	require.Equal(t, cardName, loadCardState(t, ctx, store, rename).Current)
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

	_, err := handler.ChangeAvailability(ctx, uuid.New(), 1, "unavailable")

	require.ErrorIs(t, err, command.ErrCardNotFound)
}

// 種類だけの操作を違う種類のカードにすると、見つからない扱いにする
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

func TestCardHandler_ChangeAvailabilityRejectsUnknownValue(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	handler, _ := newCardHandler(t, ctx)

	_, err := handler.ChangeAvailability(ctx, uuid.New(), 1, "retired")

	require.Equal(t, input.Errors{&input.InvalidFormat{Field: "availability"}}, err)
}

// 効果は公開した後にも外せるが、使用可のまま効果の無いスペルは公開できない。使用不可なら確かめずに公開できる
func TestCardHandler_PublishRequiresTheEffectOfAnAvailableSpell(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	handler, store := newCardHandler(t, ctx)
	spell, err := handler.RegisterSpell(ctx, uniqueCardName())
	require.NoError(t, err)
	effective, err := handler.ChangeSpellEffect(ctx, spell.ID, spell.Revision, command.SpellEffect{DrawCards: &command.SpellDrawCards{Count: 1}})
	require.NoError(t, err)
	published, err := handler.Publish(ctx, spell.ID, effective.Revision)
	require.NoError(t, err)

	removed, err := handler.ChangeSpellEffect(ctx, spell.ID, published.Revision, command.SpellEffect{})
	require.NoError(t, err)
	_, refused := handler.Publish(ctx, spell.ID, removed.Revision)
	unavailable, err := handler.ChangeAvailability(ctx, spell.ID, removed.Revision, "unavailable")
	require.NoError(t, err)
	_, publishErr := handler.Publish(ctx, spell.ID, unavailable.Revision)

	requireNotPublishable(t, refused, command.SpellEffectMissing{})
	require.NoError(t, publishErr)
	require.Equal(t, master.PublishReference{Published: true}, loadCardReference(t, ctx, store, spell.ID))
}

// 公開は今の姿をまるごと出すので、画面が見た後に性能が変わっていれば断る。使用可否の変更は性能を見ないので通る
func TestCardHandler_SpecChangeStalesPublishButNotAvailability(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	handler, _ := newCardHandler(t, ctx)
	registered, err := handler.RegisterItem(ctx, uniqueCardName())
	require.NoError(t, err)

	_, changeErr := handler.ChangeCost(ctx, registered.ID, registered.Revision, 30)
	_, publishErr := handler.Publish(ctx, registered.ID, registered.Revision)
	_, availabilityErr := handler.ChangeAvailability(ctx, registered.ID, registered.Revision, "unavailable")

	require.NoError(t, changeErr)
	require.ErrorIs(t, publishErr, command.ErrRevisionConflict)
	require.NoError(t, availabilityErr)
}

// 公開・使用可否は性能を変えないので、その前に見た revision のままでも性能を変えられる
func TestCardHandler_PublishAndAvailabilityDoNotStaleSpecChanges(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	handler, _ := newCardHandler(t, ctx)
	registered, err := handler.RegisterItem(ctx, uniqueCardName())
	require.NoError(t, err)

	_, publishErr := handler.Publish(ctx, registered.ID, registered.Revision)
	_, availabilityErr := handler.ChangeAvailability(ctx, registered.ID, registered.Revision, "unavailable")
	_, changeErr := handler.ChangeCost(ctx, registered.ID, registered.Revision, 30)

	require.NoError(t, publishErr)
	require.NoError(t, availabilityErr)
	require.NoError(t, changeErr)
}

// 性能は公開・使用可否によらず変えられる（公開した後に直せるようにする。core#223）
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
	restrictionsChanged, err := handler.ChangeCreatureRestrictions(ctx, creature.ID, statsChanged.Revision, []string{"scroll"}, []string{"wind"})
	require.NoError(t, err)
	_, creatureEffectsErr := handler.ChangeCreatureEffects(ctx, creature.ID, restrictionsChanged.Revision, []command.Effect{{Kind: command.EffectForbidInvasion}})
	require.NoError(t, creatureEffectsErr)
	categoryChanged, err := handler.ChangeItemCategory(ctx, item.ID, item.Revision, "armor")
	require.NoError(t, err)
	_, itemEffectsErr := handler.ChangeItemEffects(ctx, item.ID, categoryChanged.Revision, []command.Effect{{Kind: command.EffectHitPointsModifier, Value: new(20)}})
	require.NoError(t, itemEffectsErr)
	_, spellEffectErr := handler.ChangeSpellEffect(ctx, spell.ID, spell.Revision, command.SpellEffect{Damage: &command.SpellDamage{Amount: 30}})
	require.NoError(t, spellEffectErr)

	creatureID := resolveCardID(t, ctx, creature.ID)
	itemID := resolveCardID(t, ctx, item.ID)
	spellID := resolveCardID(t, ctx, spell.ID)
	require.Equal(t, []string{"fire", "water"}, loadCardState(t, ctx, store, card.ChangeCreatureElementsCommand{CardID: creatureID}).Elements.Strings())
	stats := loadCardState(t, ctx, store, card.ChangeCreatureStatsCommand{CardID: creatureID})
	require.Equal(t, 30, stats.Attack.Int())
	require.Equal(t, 40, stats.HitPoints.Int())
	restrictions := loadCardState(t, ctx, store, card.ChangeCreatureRestrictionsCommand{CardID: creatureID})
	require.Equal(t, []string{"scroll"}, restrictions.ItemRestrictions.Strings())
	require.Equal(t, []string{"wind"}, restrictions.PlacementRestrictions.Strings())
	require.Len(t, loadCardState(t, ctx, store, card.ChangeCreatureEffectsCommand{CardID: creatureID}).Effects, 1)
	itemState := loadCardState(t, ctx, store, card.ChangeItemEffectsCommand{CardID: itemID})
	require.Equal(t, card.ItemCategoryArmor, itemState.Category)
	require.Len(t, itemState.Effects, 1)
	require.False(t, loadCardState(t, ctx, store, card.ChangeSpellEffectCommand{CardID: spellID}).Effect.IsNone())
}

// 片方だけ変えるつもりでも、両方の全体を渡す（変えない方は今の値のまま残る）
func TestCardHandler_ChangeCreatureRestrictionsKeepsTheUnchangedSide(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	handler, store := newCardHandler(t, ctx)
	creature, err := handler.RegisterCreature(ctx, uniqueCardName())
	require.NoError(t, err)
	first, err := handler.ChangeCreatureRestrictions(ctx, creature.ID, creature.Revision, []string{"weapon"}, []string{"fire"})
	require.NoError(t, err)

	_, changeErr := handler.ChangeCreatureRestrictions(ctx, creature.ID, first.Revision, []string{"weapon", "armor"}, []string{"fire"})

	require.NoError(t, changeErr)
	restrictions := loadCardState(t, ctx, store, card.ChangeCreatureRestrictionsCommand{CardID: resolveCardID(t, ctx, creature.ID)})
	require.Equal(t, []string{"weapon", "armor"}, restrictions.ItemRestrictions.Strings())
	require.Equal(t, []string{"fire"}, restrictions.PlacementRestrictions.Strings())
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
			name: "unknown_item_category",
			change: func() error {
				_, err := handler.ChangeCreatureRestrictions(ctx, creature.ID, creature.Revision, []string{"shield"}, []string{"fire"})
				return err
			},
			want: []input.Error{&input.InvalidFormat{Field: "itemRestrictions"}},
		},
		{
			name: "duplicated_placement_element",
			change: func() error {
				_, err := handler.ChangeCreatureRestrictions(ctx, creature.ID, creature.Revision, []string{"scroll"}, []string{"fire", "fire"})
				return err
			},
			want: []input.Error{&input.InvalidFormat{Field: "placementRestrictions"}},
		},
		{
			name: "both_restrictions_invalid",
			change: func() error {
				_, err := handler.ChangeCreatureRestrictions(ctx, creature.ID, creature.Revision, []string{"shield"}, []string{"fire", "fire"})
				return err
			},
			want: []input.Error{&input.InvalidFormat{Field: "itemRestrictions"}, &input.InvalidFormat{Field: "placementRestrictions"}},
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

// コマンドと同じく、コマンドが読むタグで読んで状態を作る
func loadCardState[S any](t *testing.T, ctx context.Context, store domain.EventStore, command domain.Command[S]) S {
	t.Helper()
	loaded, err := store.Load(ctx, append(command.RevisionTags(), command.ReferenceTags()...)...)
	require.NoError(t, err)
	state, err := command.Evolve(loaded)
	require.NoError(t, err)
	return state
}

func loadCardReference(t *testing.T, ctx context.Context, store domain.EventStore, publicID uuid.UUID) master.PublishReference {
	t.Helper()
	cardID := resolveCardID(t, ctx, publicID)
	return loadPublishReference(t, ctx, store, cardID, card.PublishReferenceTags, card.EvolvePublishReference)
}

// 画面の revision になる、このカードのどれかのタグの最後のイベントの位置
func loadCardPosition(t *testing.T, ctx context.Context, store domain.EventStore, publicID uuid.UUID) int64 {
	t.Helper()
	cardID := resolveCardID(t, ctx, publicID)
	loaded, err := store.Load(ctx, append(card.PublishReferenceTags(cardID), card.SpecTag(cardID), card.NameOwnerTag(cardID))...)
	require.NoError(t, err)
	require.NotEmpty(t, loaded)
	return loaded[len(loaded)-1].Position
}

// 共有の core_test で同時に動くほかのテストと名前のタグが重ならないよう、毎回変える
func uniqueCardName() string {
	return uuid.NewString()
}
