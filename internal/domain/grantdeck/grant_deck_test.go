package grantdeck_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card/cardtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck/grantdecktest"
)

func TestNewName_TrimsAndChecksLength(t *testing.T) {
	name, err := grantdeck.NewName(" 火のデッキ ")
	require.NoError(t, err)
	require.Equal(t, "火のデッキ", name.String())

	_, err = grantdeck.NewName(strings.Repeat("あ", grantdeck.MaxNameLength))
	require.NoError(t, err)
}

func TestNewName_RejectsInvalidValue(t *testing.T) {
	tests := map[string]struct {
		value string
		want  error
	}{
		"blank":    {value: " 　", want: grantdeck.ErrNameEmpty},
		"too_long": {value: strings.Repeat("あ", grantdeck.MaxNameLength+1), want: grantdeck.ErrNameTooLong},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := grantdeck.NewName(tt.value)

			require.ErrorIs(t, err, tt.want)
		})
	}
}

func TestStatus_Transitions(t *testing.T) {
	tests := map[string]struct {
		from        grantdeck.Status
		retire      bool
		want        grantdeck.Status
		wantChanged bool
		wantErr     error
	}{
		"publish_draft":     {from: grantdeck.StatusDraft, want: grantdeck.StatusPublished, wantChanged: true},
		"publish_retired":   {from: grantdeck.StatusRetired, want: grantdeck.StatusPublished, wantChanged: true},
		"publish_published": {from: grantdeck.StatusPublished, want: grantdeck.StatusPublished},
		"retire_published":  {from: grantdeck.StatusPublished, retire: true, want: grantdeck.StatusRetired, wantChanged: true},
		"retire_retired":    {from: grantdeck.StatusRetired, retire: true, want: grantdeck.StatusRetired},
		"retire_draft":      {from: grantdeck.StatusDraft, retire: true, want: grantdeck.StatusDraft, wantErr: grantdeck.ErrInvalidStatusTransition},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			move := tt.from.Publish
			if tt.retire {
				move = tt.from.Retire
			}

			status, changed, err := move()

			require.ErrorIs(t, err, tt.wantErr)
			require.Equal(t, tt.want, status)
			require.Equal(t, tt.wantChanged, changed)
		})
	}
}

func TestDecideGrantDeckRegister_MakesAnEmptyDraftWithTheName(t *testing.T) {
	f := newFixture(t)

	events := f.register(t, "火のデッキ")

	require.Equal(t, []domain.Event{
		&grantdeck.GrantDeckRegisteredEvent{EventMeta: domain.NewEventMeta(changedAt), GrantDeckID: f.id, PublicID: publicID, RegisteredByOperatorID: f.operatorID},
		&grantdeck.GrantDeckNameRegisteredEvent{EventMeta: domain.NewEventMeta(changedAt), Name: grantdecktest.Name(t, "火のデッキ"), GrantDeckID: f.id},
	}, events)
	require.Equal(t, []domain.Tag{grantdeck.GrantDeckSpecTag(f.id), grantdeck.GrantDeckLifecycleTag(f.id)}, events[0].Tags())
	require.Equal(t, grantdeck.StatusDraft, f.status(t, events...))
	require.Empty(t, f.cards(t, events...))
}

// 発行した ID の配布デッキがもう登録されているのは、ID の使い回し（コードの誤り）
func TestDecideGrantDeckRegister_RejectsWhenAlreadyRegistered(t *testing.T) {
	f := newFixture(t)
	name := grantdecktest.Name(t, "水のデッキ")

	_, err := grantdeck.DecideGrantDeckRegister(evolve(t, grantdeck.GrantDeckRegisterBoundary(f.id, name), f.draft(t)...), grantdeck.GrantDeckRegisterCommand{GrantDeckID: f.id, Name: name}, changedAt)

	require.ErrorIs(t, err, grantdeck.ErrInvalidGrantDeckState)
}

// 名前は状態によらずすべての配布デッキの中で一意で、正規化した名前で比べる
func TestDecideGrantDeckRegister_RejectsNameInUse(t *testing.T) {
	f := newFixture(t)
	other := f.other(t, 21)
	name := grantdecktest.Name(t, "ＡＢＣ")

	_, err := grantdeck.DecideGrantDeckRegister(evolve(t, grantdeck.GrantDeckRegisterBoundary(other.id, name), f.register(t, "abc")...), grantdeck.GrantDeckRegisterCommand{GrantDeckID: other.id, Name: name}, changedAt)

	require.ErrorIs(t, err, grantdeck.ErrNameAlreadyRegistered)
}

// 変わった分だけを、カードの ID の順に持つ。外すカードは今の枚数だけ引く
func TestDecideGrantDeckSetCardCounts_EmitsTheChangesInCardOrder(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedCards(t, 1, 2, 3))
	history = then(history, f.setCounts(t, f.setCountsCommand(t, map[int64]int{3: 1, 2: 2}), history...))

	events := f.setCounts(t, f.setCountsCommand(t, map[int64]int{1: 2, 2: 2}, 3, 3, 4), history...)

	require.Equal(t, []domain.Event{&grantdeck.GrantDeckCardCountsChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), GrantDeckID: f.id,
		Changes:             []grantdeck.GrantDeckCardCountChange{{CardID: cardtest.ID(t, 1), Delta: 2}, {CardID: cardtest.ID(t, 3), Delta: -1}},
		ChangedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, map[card.ID]card.DeckQuantity{cardtest.ID(t, 1): f.quantity(t, 2), cardtest.ID(t, 2): f.quantity(t, 2)}, f.cards(t, then(history, events)...))
}

func TestDecideGrantDeckSetCardCounts_EmitsNothingWhenUnchanged(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedCards(t, 1))
	history = then(history, f.setCounts(t, f.setCountsCommand(t, map[int64]int{1: 2}), history...))

	events := f.setCounts(t, f.setCountsCommand(t, map[int64]int{1: 2}, 9), history...)

	require.Empty(t, events)
}

func TestDecideGrantDeckSetCardCounts_RejectsInvalidChanges(t *testing.T) {
	tests := map[string]struct {
		set    map[int64]int
		remove []int64
		want   error
	}{
		"set_and_removed": {set: map[int64]int{1: 1}, remove: []int64{1}, want: grantdeck.ErrCardConflict},
		"over_the_total":  {set: map[int64]int{1: 3, 2: 3}, want: grantdeck.ErrTotalCountTooLarge},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			cmd := f.setCountsCommand(t, tt.set, tt.remove...)

			_, err := grantdeck.DecideGrantDeckSetCardCounts(evolve(t, f.setCountsBoundary(cmd), then(f.draft(t), publishedCards(t, 1, 2))...), cmd, changedAt)

			require.ErrorIs(t, err, tt.want)
		})
	}
}

// 新しく入れるカードは公開中だけ。準備中・使用不可・まだ無いカードを、カードの ID の順にまとめて返す（2026-12-14 オーナー。core#228）
func TestDecideGrantDeckSetCardCounts_RejectsNewCardsNotPublished(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), registeredCards(t, 1))
	history = then(history, publishedCards(t, 2, 4))
	history = then(history, retiredCards(t, 2))
	cmd := f.setCountsCommand(t, map[int64]int{4: 1, 3: 1, 2: 1, 1: 1})

	_, err := grantdeck.DecideGrantDeckSetCardCounts(evolve(t, f.setCountsBoundary(cmd), history...), cmd, changedAt)

	unavailable, ok := errors.AsType[*grantdeck.CardsUnavailableError](err)
	require.True(t, ok)
	require.ErrorIs(t, err, grantdeck.ErrCardUnavailable)
	require.Equal(t, []card.ID{cardtest.ID(t, 1), cardtest.ID(t, 2), cardtest.ID(t, 3)}, unavailable.CardIDs)
}

// 今入っているカードは、使用不可になっていても残せ、枚数も変えられる（外さずに、ほかのカードだけを変えられるように）
func TestDecideGrantDeckSetCardCounts_KeepsCardsAlreadyInTheDeckAfterTheyAreRetired(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedCards(t, 1, 2))
	history = then(history, f.setCounts(t, f.setCountsCommand(t, map[int64]int{1: 1}), history...))
	history = then(history, retiredCards(t, 1))

	events := f.setCounts(t, f.setCountsCommand(t, map[int64]int{1: 2, 2: 1}), history...)

	require.Equal(t, []grantdeck.GrantDeckCardCountChange{{CardID: cardtest.ID(t, 1), Delta: 1}, {CardID: cardtest.ID(t, 2), Delta: 1}}, events[0].(*grantdeck.GrantDeckCardCountsChangedEvent).Changes)
}

// 枚数を決めるカードのライフサイクルのタグは読むだけ。保存の条件では読んだ版が進んでいないことだけを確かめ、書く版には入れない。
// 画面の revision と比べる位置も、配布デッキの性能のイベントだけ（カードの公開・使用不可で、画面が見た配布デッキを古くしない）
func TestGrantDeckSetCardCountsBoundary_ReadsTheCardLifecycleWithoutWritingOrComparingIt(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedCards(t, 1))
	cmd := f.setCountsCommand(t, map[int64]int{1: 1})
	b := f.setCountsBoundary(cmd)

	loaded := load(b, history...)

	require.Equal(t, domain.Versions{card.CardLifecycleTag(cardtest.ID(t, 1)): 2}, b.Condition(loaded).Read)
	require.NotContains(t, b.Condition(loaded).Write, card.CardLifecycleTag(cardtest.ID(t, 1)))
	require.Equal(t, int64(1), b.Condition(loaded).Write[grantdeck.GrantDeckSpecTag(f.id)])
	require.Equal(t, int64(1), b.Position(loaded))
}

func TestEvolveGrantDeck_RejectsGrantDeckNotRegisteredOrDeleted(t *testing.T) {
	f := newFixture(t)
	draft := f.draft(t)
	deleted := then(draft, f.delete(t, draft...))
	name := grantdecktest.Name(t, "水のデッキ")

	for _, history := range [][]domain.Event{nil, deleted} {
		_, setCounts := grantdeck.GrantDeckSetCardCountsBoundary(f.id, nil).Evolve(load(grantdeck.GrantDeckSetCardCountsBoundary(f.id, nil), history...))
		_, publish := grantdeck.GrantDeckPublishBoundary(f.id).Evolve(load(grantdeck.GrantDeckPublishBoundary(f.id), history...))
		_, retire := grantdeck.GrantDeckRetireBoundary(f.id).Evolve(load(grantdeck.GrantDeckRetireBoundary(f.id), history...))
		_, rename := grantdeck.GrantDeckRenameBoundary(f.id, name).Evolve(load(grantdeck.GrantDeckRenameBoundary(f.id, name), history...))
		_, deleteErr := grantdeck.GrantDeckDeleteBoundary(f.id).Evolve(load(grantdeck.GrantDeckDeleteBoundary(f.id), history...))

		require.ErrorIs(t, setCounts, grantdeck.ErrGrantDeckNotFound)
		require.ErrorIs(t, publish, grantdeck.ErrGrantDeckNotFound)
		require.ErrorIs(t, retire, grantdeck.ErrGrantDeckNotFound)
		require.ErrorIs(t, rename, grantdeck.ErrGrantDeckNotFound)
		require.ErrorIs(t, deleteErr, grantdeck.ErrGrantDeckNotFound)
	}
}

// 1 回の Load にほかの面・リソースのイベントが並んでも、それぞれのタグを持つイベントだけを当てる
func TestEvolveGrantDeck_AppliesOnlyEventsWithItsTag(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedCards(t, 1))
	history = then(history, f.setCounts(t, f.setCountsCommand(t, map[int64]int{1: 2}), history...))
	history = then(history, f.publish(t, history...))

	cards, cardsErr := grantdeck.EvolveGrantDeckSetCardCounts(f.id, nil, recordedEvents(history...))
	status, statusErr := grantdeck.EvolveGrantDeckPublish(f.id, recordedEvents(history...))

	require.NoError(t, cardsErr)
	require.NoError(t, statusErr)
	require.Equal(t, map[card.ID]card.DeckQuantity{cardtest.ID(t, 1): f.quantity(t, 2)}, cards.Cards)
	require.Equal(t, grantdeck.StatusPublished, status.Status)
}

// 公開はカードの構成を見ないので、空のデッキも公開できる（合計は使うときに確かめる。2026-12-11 オーナー。core#223）
func TestDecideGrantDeckPublish_PublishesWithoutCheckingTheCards(t *testing.T) {
	f := newFixture(t)

	events := f.publish(t, f.draft(t)...)

	require.Equal(t, []domain.Event{&grantdeck.GrantDeckPublishedEvent{EventMeta: domain.NewEventMeta(changedAt), GrantDeckID: f.id, PublishedByOperatorID: f.operatorID}}, events)
	require.Equal(t, []domain.Tag{grantdeck.GrantDeckLifecycleTag(f.id)}, events[0].Tags())
}

func TestDecideGrantDeckStatus_MovesAndIgnoresTheSameStatus(t *testing.T) {
	f := newFixture(t)
	published := f.published(t)

	republished := f.publish(t, published...)
	retiredEvents := f.retire(t, published...)
	retired := then(published, retiredEvents)
	reretired := f.retire(t, retired...)

	require.Equal(t, grantdeck.StatusPublished, f.status(t, published...))
	require.Empty(t, republished)
	require.Equal(t, []domain.Event{&grantdeck.GrantDeckRetiredEvent{EventMeta: domain.NewEventMeta(changedAt), GrantDeckID: f.id, RetiredByOperatorID: f.operatorID}}, retiredEvents)
	require.Equal(t, grantdeck.StatusRetired, f.status(t, retired...))
	require.Empty(t, reretired)
}

func TestDecideGrantDeckRetire_RejectsDraft(t *testing.T) {
	f := newFixture(t)

	_, err := grantdeck.DecideGrantDeckRetire(evolve(t, grantdeck.GrantDeckRetireBoundary(f.id), f.draft(t)...), grantdeck.GrantDeckRetireCommand{GrantDeckID: f.id}, changedAt)

	require.ErrorIs(t, err, grantdeck.ErrInvalidStatusTransition)
}

// 削除は、性能・ライフサイクルの状態のタグと、名簿の持ち主・今の名前のタグを書く。名前を手放し、ほかの配布デッキが使える
func TestDecideGrantDeckDelete_DeletesTheDraftAndReleasesItsName(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)

	events := f.delete(t, history...)

	require.Equal(t, []domain.Event{&grantdeck.GrantDeckDeletedEvent{
		EventMeta: domain.NewEventMeta(changedAt), GrantDeckID: f.id, Name: grantdecktest.Name(t, "火のデッキ"), DeletedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{
		grantdeck.GrantDeckSpecTag(f.id), grantdeck.GrantDeckLifecycleTag(f.id), grantdeck.GrantDeckNameTag(grantdecktest.Name(t, "火のデッキ")), grantdeck.GrantDeckNameOwnerTag(f.id),
	}, events[0].Tags())
	f.other(t, 21).register(t, "火のデッキ", then(history, events)...)
}

// 今の名前のタグは読む前に分からないが、持ち主のタグで読んだ名前のイベントに付いた版で書く
// （ほかの配布デッキが手放したあとに得た名前でも、手放したイベントの分まで数えた版になる）。比べる位置は持ち主のイベントまで含む
func TestGrantDeckDeleteBoundary_WritesTheCurrentNameTagAtItsVersion(t *testing.T) {
	f := newFixture(t)
	other := f.other(t, 21)
	history := other.register(t, "火のデッキ")
	history = then(history, f.register(t, "水のデッキ", history...))
	history = then(history, other.rename(t, "炎のデッキ", history...))
	history = then(history, f.rename(t, "火のデッキ", history...))
	b := grantdeck.GrantDeckDeleteBoundary(f.id)

	loaded := load(b, history...)

	require.Equal(t, grantdecktest.Name(t, "火のデッキ"), evolve(t, b, history...).Name)
	require.Equal(t, int64(3), b.Condition(loaded).Write[grantdeck.GrantDeckNameTag(grantdecktest.Name(t, "火のデッキ"))])
	require.Equal(t, int64(6), b.Position(loaded))
}

func TestDecideGrantDeckDelete_RejectsNotDraft(t *testing.T) {
	f := newFixture(t)

	_, err := grantdeck.DecideGrantDeckDelete(evolve(t, grantdeck.GrantDeckDeleteBoundary(f.id), f.published(t)...), grantdeck.GrantDeckDeleteCommand{GrantDeckID: f.id}, changedAt)

	require.ErrorIs(t, err, grantdeck.ErrNotDraft)
}

func TestGrantDeckNameTag_UsesNormalizedName(t *testing.T) {
	require.Equal(t, grantdeck.GrantDeckNameTag(grantdecktest.Name(t, " abc ")), grantdeck.GrantDeckNameTag(grantdecktest.Name(t, "ＡＢＣ")))
}

// 名前を変えると、前の名前は手放され、ほかの配布デッキが使える
func TestDecideGrantDeckRename_ReleasesThePreviousName(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)

	events := f.rename(t, "炎のデッキ", history...)

	require.Equal(t, []domain.Event{&grantdeck.GrantDeckNameChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), PreviousName: grantdecktest.Name(t, "火のデッキ"), Name: grantdecktest.Name(t, "炎のデッキ"), GrantDeckID: f.id, ChangedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{grantdeck.GrantDeckNameTag(grantdecktest.Name(t, "火のデッキ")), grantdeck.GrantDeckNameTag(grantdecktest.Name(t, "炎のデッキ")), grantdeck.GrantDeckNameOwnerTag(f.id)}, events[0].Tags())
	f.other(t, 21).register(t, "火のデッキ", then(history, events)...)
}

func TestDecideGrantDeckRename_RejectsNameUsedByAnotherGrantDeck(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)
	history = then(history, f.other(t, 21).register(t, "水のデッキ", history...))
	name := grantdecktest.Name(t, "水のデッキ")

	_, err := grantdeck.DecideGrantDeckRename(evolve(t, grantdeck.GrantDeckRenameBoundary(f.id, name), history...), grantdeck.GrantDeckRenameCommand{GrantDeckID: f.id, Name: name}, changedAt)

	require.ErrorIs(t, err, grantdeck.ErrNameAlreadyRegistered)
}

func TestDecideGrantDeckRename_IgnoresTheSameName(t *testing.T) {
	f := newFixture(t)

	events := f.rename(t, "火のデッキ", f.draft(t)...)

	require.Empty(t, events)
}

// 保存した payload から同じイベントに戻る（名前は Go の項目名。項目名を変えると保存済みのイベントが読めなくなる）
func TestGrantDeckEvents_PayloadRoundTrips(t *testing.T) {
	f := newFixture(t)
	draft := f.draft(t)
	published := f.published(t)
	events := slices.Clone(draft)
	events = append(events, f.setCounts(t, f.setCountsCommand(t, map[int64]int{1: 3, 2: 2}), then(draft, publishedCards(t, 1, 2))...)...)
	events = append(events, f.publish(t, draft...)...)
	events = append(events, f.retire(t, published...)...)
	events = append(events, f.rename(t, "炎のデッキ", draft...)...)
	events = append(events, f.delete(t, draft...)...)
	decoders := map[domain.EventName]domain.EventDecoder{}
	for _, def := range grantdeck.Types().EventTypes {
		decoders[def.Name] = def.Decode
	}

	require.Len(t, events, len(decoders))
	for _, event := range events {
		t.Run(event.EventType().String(), func(t *testing.T) {
			payload, err := domain.MarshalPayload(event)
			require.NoError(t, err)

			restored, err := decoders[event.EventType()](event.GetMeta(), event.SchemaVersion(), payload)

			require.NoError(t, err)
			require.Equal(t, event, restored)
		})
	}
}
