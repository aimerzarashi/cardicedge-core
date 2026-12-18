package npcdeck_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card/cardtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck/npcdecktest"
)

func TestNewName_TrimsAndChecksLength(t *testing.T) {
	name, err := npcdeck.NewName(" 火のデッキ ")
	require.NoError(t, err)
	require.Equal(t, "火のデッキ", name.String())

	_, err = npcdeck.NewName(strings.Repeat("あ", npcdeck.MaxNameLength))
	require.NoError(t, err)
}

func TestNewName_RejectsInvalidValue(t *testing.T) {
	tests := map[string]struct {
		value string
		want  error
	}{
		"blank":    {value: " 　", want: npcdeck.ErrNameEmpty},
		"too_long": {value: strings.Repeat("あ", npcdeck.MaxNameLength+1), want: npcdeck.ErrNameTooLong},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := npcdeck.NewName(tt.value)

			require.ErrorIs(t, err, tt.want)
		})
	}
}

func TestStatus_Transitions(t *testing.T) {
	tests := map[string]struct {
		from        npcdeck.Status
		retire      bool
		want        npcdeck.Status
		wantChanged bool
		wantErr     error
	}{
		"publish_draft":     {from: npcdeck.StatusDraft, want: npcdeck.StatusPublished, wantChanged: true},
		"publish_retired":   {from: npcdeck.StatusRetired, want: npcdeck.StatusPublished, wantChanged: true},
		"publish_published": {from: npcdeck.StatusPublished, want: npcdeck.StatusPublished},
		"retire_published":  {from: npcdeck.StatusPublished, retire: true, want: npcdeck.StatusRetired, wantChanged: true},
		"retire_retired":    {from: npcdeck.StatusRetired, retire: true, want: npcdeck.StatusRetired},
		"retire_draft":      {from: npcdeck.StatusDraft, retire: true, want: npcdeck.StatusDraft, wantErr: npcdeck.ErrInvalidStatusTransition},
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

func TestDecideNPCDeckRegister_MakesAnEmptyDraftWithTheName(t *testing.T) {
	f := newFixture(t)

	events := f.register(t, "火のデッキ")

	require.Equal(t, []domain.Event{
		&npcdeck.NPCDeckRegisteredEvent{EventMeta: domain.NewEventMeta(changedAt), NPCDeckID: f.id, PublicID: publicID, RegisteredByOperatorID: f.operatorID},
		&npcdeck.NPCDeckNameRegisteredEvent{EventMeta: domain.NewEventMeta(changedAt), Name: npcdecktest.Name(t, "火のデッキ"), NPCDeckID: f.id},
	}, events)
	require.Equal(t, []domain.Tag{npcdeck.NPCDeckSpecTag(f.id), npcdeck.NPCDeckLifecycleTag(f.id)}, events[0].WriteTags())
	require.Equal(t, npcdeck.StatusDraft, f.status(t, events...))
	require.Empty(t, f.cards(t, events...))
}

// 発行した ID の NPC のデッキがもう登録されているのは、ID の使い回し（コードの誤り）
func TestDecideNPCDeckRegister_RejectsWhenAlreadyRegistered(t *testing.T) {
	f := newFixture(t)
	name := npcdecktest.Name(t, "水のデッキ")

	_, err := npcdeck.DecideNPCDeckRegister(evolve(t, npcdeck.NPCDeckRegisterBoundary(f.id, name), f.draft(t)...), npcdeck.NPCDeckRegisterCommand{NPCDeckID: f.id, Name: name}, changedAt)

	require.ErrorIs(t, err, npcdeck.ErrInvalidNPCDeckState)
}

// 名前は状態によらずすべての NPC のデッキの中で一意で、正規化した名前で比べる
func TestDecideNPCDeckRegister_RejectsNameInUse(t *testing.T) {
	f := newFixture(t)
	other := f.other(t, 21)
	name := npcdecktest.Name(t, "ＡＢＣ")

	_, err := npcdeck.DecideNPCDeckRegister(evolve(t, npcdeck.NPCDeckRegisterBoundary(other.id, name), f.register(t, "abc")...), npcdeck.NPCDeckRegisterCommand{NPCDeckID: other.id, Name: name}, changedAt)

	require.ErrorIs(t, err, npcdeck.ErrNameAlreadyRegistered)
}

// 変わった分だけを、カードの ID の順に持つ。外すカードは今の枚数だけ引く
func TestDecideNPCDeckSetCardCounts_EmitsTheChangesInCardOrder(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedCards(t, 1, 2, 3))
	history = then(history, f.setCounts(t, f.setCountsCommand(t, map[int64]int{3: 1, 2: 2}), history...))

	events := f.setCounts(t, f.setCountsCommand(t, map[int64]int{1: 2, 2: 2}, 3, 3, 4), history...)

	require.Equal(t, []domain.Event{&npcdeck.NPCDeckCardCountsChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), NPCDeckID: f.id,
		Changes:             []npcdeck.NPCDeckCardCountChange{{CardID: cardtest.ID(t, 1), Delta: 2}, {CardID: cardtest.ID(t, 3), Delta: -1}},
		ChangedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, map[card.ID]card.DeckQuantity{cardtest.ID(t, 1): f.quantity(t, 2), cardtest.ID(t, 2): f.quantity(t, 2)}, f.cards(t, then(history, events)...))
}

func TestDecideNPCDeckSetCardCounts_EmitsNothingWhenUnchanged(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedCards(t, 1))
	history = then(history, f.setCounts(t, f.setCountsCommand(t, map[int64]int{1: 2}), history...))

	events := f.setCounts(t, f.setCountsCommand(t, map[int64]int{1: 2}, 9), history...)

	require.Empty(t, events)
}

func TestDecideNPCDeckSetCardCounts_RejectsInvalidChanges(t *testing.T) {
	tests := map[string]struct {
		set    map[int64]int
		remove []int64
		want   error
	}{
		"set_and_removed": {set: map[int64]int{1: 1}, remove: []int64{1}, want: npcdeck.ErrCardConflict},
		"over_the_total":  {set: map[int64]int{1: 3, 2: 3}, want: npcdeck.ErrTotalCountTooLarge},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			cmd := f.setCountsCommand(t, tt.set, tt.remove...)

			_, err := npcdeck.DecideNPCDeckSetCardCounts(evolve(t, f.setCountsBoundary(cmd), then(f.draft(t), publishedCards(t, 1, 2))...), cmd, changedAt)

			require.ErrorIs(t, err, tt.want)
		})
	}
}

// 新しく入れるカードは公開中だけ。準備中・使用不可・まだ無いカードを、カードの ID の順にまとめて返す（2026-12-14 オーナー。core#228）
func TestDecideNPCDeckSetCardCounts_RejectsNewCardsNotPublished(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), registeredCards(t, 1))
	history = then(history, publishedCards(t, 2, 4))
	history = then(history, retiredCards(t, 2))
	cmd := f.setCountsCommand(t, map[int64]int{4: 1, 3: 1, 2: 1, 1: 1})

	_, err := npcdeck.DecideNPCDeckSetCardCounts(evolve(t, f.setCountsBoundary(cmd), history...), cmd, changedAt)

	unavailable, ok := errors.AsType[*npcdeck.CardsUnavailableError](err)
	require.True(t, ok)
	require.ErrorIs(t, err, npcdeck.ErrCardUnavailable)
	require.Equal(t, []card.ID{cardtest.ID(t, 1), cardtest.ID(t, 2), cardtest.ID(t, 3)}, unavailable.CardIDs)
}

// 今入っているカードは、使用不可になっていても残せ、枚数も変えられる（外さずに、ほかのカードだけを変えられるように）
func TestDecideNPCDeckSetCardCounts_KeepsCardsAlreadyInTheDeckAfterTheyAreRetired(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedCards(t, 1, 2))
	history = then(history, f.setCounts(t, f.setCountsCommand(t, map[int64]int{1: 1}), history...))
	history = then(history, retiredCards(t, 1))

	events := f.setCounts(t, f.setCountsCommand(t, map[int64]int{1: 2, 2: 1}), history...)

	require.Equal(t, []npcdeck.NPCDeckCardCountChange{{CardID: cardtest.ID(t, 1), Delta: 1}, {CardID: cardtest.ID(t, 2), Delta: 1}}, events[0].(*npcdeck.NPCDeckCardCountsChangedEvent).Changes)
}

// 枚数を決めるカードのライフサイクルのタグは読むだけ。保存の条件では読んだ版が進んでいないことだけを確かめ、書く版には入れない。
// 画面の revision と比べる位置も、NPC のデッキの性能のイベントだけ（カードの公開・使用不可で、画面が見た NPC のデッキを古くしない）
func TestNPCDeckSetCardCountsBoundary_ReadsTheCardLifecycleWithoutWritingOrComparingIt(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedCards(t, 1))
	cmd := f.setCountsCommand(t, map[int64]int{1: 1})
	b := f.setCountsBoundary(cmd)

	loaded := load(b, history...)

	require.Equal(t, domain.Versions{card.LifecycleTag(cardtest.ID(t, 1)): 2}, b.Condition(loaded).Read)
	require.NotContains(t, b.Condition(loaded).Write, card.LifecycleTag(cardtest.ID(t, 1)))
	require.Equal(t, int64(1), b.Condition(loaded).Write[npcdeck.NPCDeckSpecTag(f.id)])
	require.Equal(t, int64(1), b.Position(loaded))
}

func TestEvolveNPCDeck_RejectsNPCDeckNotRegisteredOrDeleted(t *testing.T) {
	f := newFixture(t)
	draft := f.draft(t)
	deleted := then(draft, f.delete(t, draft...))
	name := npcdecktest.Name(t, "水のデッキ")

	for _, history := range [][]domain.Event{nil, deleted} {
		_, setCounts := npcdeck.NPCDeckSetCardCountsBoundary(f.id, nil).Evolve(load(npcdeck.NPCDeckSetCardCountsBoundary(f.id, nil), history...))
		_, publish := npcdeck.NPCDeckPublishBoundary(f.id).Evolve(load(npcdeck.NPCDeckPublishBoundary(f.id), history...))
		_, retire := npcdeck.NPCDeckRetireBoundary(f.id).Evolve(load(npcdeck.NPCDeckRetireBoundary(f.id), history...))
		_, rename := npcdeck.NPCDeckRenameBoundary(f.id, name).Evolve(load(npcdeck.NPCDeckRenameBoundary(f.id, name), history...))
		_, deleteErr := npcdeck.NPCDeckDeleteBoundary(f.id).Evolve(load(npcdeck.NPCDeckDeleteBoundary(f.id), history...))

		require.ErrorIs(t, setCounts, npcdeck.ErrNPCDeckNotFound)
		require.ErrorIs(t, publish, npcdeck.ErrNPCDeckNotFound)
		require.ErrorIs(t, retire, npcdeck.ErrNPCDeckNotFound)
		require.ErrorIs(t, rename, npcdeck.ErrNPCDeckNotFound)
		require.ErrorIs(t, deleteErr, npcdeck.ErrNPCDeckNotFound)
	}
}

// 1 回の Load にほかの面・リソースのイベントが並んでも、それぞれのタグを持つイベントだけを当てる
func TestEvolveNPCDeck_AppliesOnlyEventsWithItsTag(t *testing.T) {
	f := newFixture(t)
	history := then(f.draft(t), publishedCards(t, 1))
	history = then(history, f.setCounts(t, f.setCountsCommand(t, map[int64]int{1: 2}), history...))
	history = then(history, f.publish(t, history...))

	cards, cardsErr := npcdeck.EvolveNPCDeckSetCardCounts(f.id, nil, recordedEvents(history...))
	status, statusErr := npcdeck.EvolveNPCDeckPublish(f.id, recordedEvents(history...))

	require.NoError(t, cardsErr)
	require.NoError(t, statusErr)
	require.Equal(t, map[card.ID]card.DeckQuantity{cardtest.ID(t, 1): f.quantity(t, 2)}, cards.Cards)
	require.Equal(t, npcdeck.StatusPublished, status.Status)
}

// 公開はカードの構成を見ないので、空のデッキも公開できる（合計は使うときに確かめる。2026-12-11 オーナー。core#223）
func TestDecideNPCDeckPublish_PublishesWithoutCheckingTheCards(t *testing.T) {
	f := newFixture(t)

	events := f.publish(t, f.draft(t)...)

	require.Equal(t, []domain.Event{&npcdeck.NPCDeckPublishedEvent{EventMeta: domain.NewEventMeta(changedAt), NPCDeckID: f.id, PublishedByOperatorID: f.operatorID}}, events)
	require.Equal(t, []domain.Tag{npcdeck.NPCDeckLifecycleTag(f.id)}, events[0].WriteTags())
}

func TestDecideNPCDeckStatus_MovesAndIgnoresTheSameStatus(t *testing.T) {
	f := newFixture(t)
	published := f.published(t)

	republished := f.publish(t, published...)
	retiredEvents := f.retire(t, published...)
	retired := then(published, retiredEvents)
	reretired := f.retire(t, retired...)

	require.Equal(t, npcdeck.StatusPublished, f.status(t, published...))
	require.Empty(t, republished)
	require.Equal(t, []domain.Event{&npcdeck.NPCDeckRetiredEvent{EventMeta: domain.NewEventMeta(changedAt), NPCDeckID: f.id, RetiredByOperatorID: f.operatorID}}, retiredEvents)
	require.Equal(t, npcdeck.StatusRetired, f.status(t, retired...))
	require.Empty(t, reretired)
}

func TestDecideNPCDeckRetire_RejectsDraft(t *testing.T) {
	f := newFixture(t)

	_, err := npcdeck.DecideNPCDeckRetire(evolve(t, npcdeck.NPCDeckRetireBoundary(f.id), f.draft(t)...), npcdeck.NPCDeckRetireCommand{NPCDeckID: f.id}, changedAt)

	require.ErrorIs(t, err, npcdeck.ErrInvalidStatusTransition)
}

// 削除は、性能・ライフサイクルの状態のタグと、名簿の持ち主・今の名前のタグを書く。名前を手放し、ほかの NPC のデッキが使える
func TestDecideNPCDeckDelete_DeletesTheDraftAndReleasesItsName(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)

	events := f.delete(t, history...)

	require.Equal(t, []domain.Event{&npcdeck.NPCDeckDeletedEvent{
		EventMeta: domain.NewEventMeta(changedAt), NPCDeckID: f.id, Name: npcdecktest.Name(t, "火のデッキ"), DeletedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{
		npcdeck.NPCDeckSpecTag(f.id), npcdeck.NPCDeckLifecycleTag(f.id), npcdeck.NPCDeckNameTag(npcdecktest.Name(t, "火のデッキ")), npcdeck.NPCDeckNameOwnerTag(f.id),
	}, events[0].WriteTags())
	f.other(t, 21).register(t, "火のデッキ", then(history, events)...)
}

// 今の名前のタグは読む前に分からないが、持ち主のタグで読んだ名前のイベントに付いた版で書く
// （ほかの NPC のデッキが手放したあとに得た名前でも、手放したイベントの分まで数えた版になる）。比べる位置は持ち主のイベントまで含む
func TestNPCDeckDeleteBoundary_WritesTheCurrentNameTagAtItsVersion(t *testing.T) {
	f := newFixture(t)
	other := f.other(t, 21)
	history := other.register(t, "火のデッキ")
	history = then(history, f.register(t, "水のデッキ", history...))
	history = then(history, other.rename(t, "炎のデッキ", history...))
	history = then(history, f.rename(t, "火のデッキ", history...))
	b := npcdeck.NPCDeckDeleteBoundary(f.id)

	loaded := load(b, history...)

	require.Equal(t, npcdecktest.Name(t, "火のデッキ"), evolve(t, b, history...).Name)
	require.Equal(t, int64(3), b.Condition(loaded).Write[npcdeck.NPCDeckNameTag(npcdecktest.Name(t, "火のデッキ"))])
	require.Equal(t, int64(6), b.Position(loaded))
}

func TestDecideNPCDeckDelete_RejectsNotDraft(t *testing.T) {
	f := newFixture(t)

	_, err := npcdeck.DecideNPCDeckDelete(evolve(t, npcdeck.NPCDeckDeleteBoundary(f.id), f.published(t)...), npcdeck.NPCDeckDeleteCommand{NPCDeckID: f.id}, changedAt)

	require.ErrorIs(t, err, npcdeck.ErrNotDraft)
}

func TestNPCDeckNameTag_UsesNormalizedName(t *testing.T) {
	require.Equal(t, npcdeck.NPCDeckNameTag(npcdecktest.Name(t, " abc ")), npcdeck.NPCDeckNameTag(npcdecktest.Name(t, "ＡＢＣ")))
}

// 名前を変えると、前の名前は手放され、ほかの NPC のデッキが使える
func TestDecideNPCDeckRename_ReleasesThePreviousName(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)

	events := f.rename(t, "炎のデッキ", history...)

	require.Equal(t, []domain.Event{&npcdeck.NPCDeckNameChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), PreviousName: npcdecktest.Name(t, "火のデッキ"), Name: npcdecktest.Name(t, "炎のデッキ"), NPCDeckID: f.id, ChangedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{npcdeck.NPCDeckNameTag(npcdecktest.Name(t, "火のデッキ")), npcdeck.NPCDeckNameTag(npcdecktest.Name(t, "炎のデッキ")), npcdeck.NPCDeckNameOwnerTag(f.id)}, events[0].WriteTags())
	f.other(t, 21).register(t, "火のデッキ", then(history, events)...)
}

func TestDecideNPCDeckRename_RejectsNameUsedByAnotherNPCDeck(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)
	history = then(history, f.other(t, 21).register(t, "水のデッキ", history...))
	name := npcdecktest.Name(t, "水のデッキ")

	_, err := npcdeck.DecideNPCDeckRename(evolve(t, npcdeck.NPCDeckRenameBoundary(f.id, name), history...), npcdeck.NPCDeckRenameCommand{NPCDeckID: f.id, Name: name}, changedAt)

	require.ErrorIs(t, err, npcdeck.ErrNameAlreadyRegistered)
}

func TestDecideNPCDeckRename_IgnoresTheSameName(t *testing.T) {
	f := newFixture(t)

	events := f.rename(t, "火のデッキ", f.draft(t)...)

	require.Empty(t, events)
}

// 保存した payload から同じイベントに戻る（名前は Go の項目名。項目名を変えると保存済みのイベントが読めなくなる）
func TestNPCDeckEvents_PayloadRoundTrips(t *testing.T) {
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
	for _, def := range npcdeck.Types().EventTypes {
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
