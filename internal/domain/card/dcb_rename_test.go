package card_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card/cardtest"
)

// 名前を変えると、前の名前は手放され、ほかのカードの登録から使える
func TestDecideCardRename_ReleasesThePreviousName(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)

	events := f.rename(t, "竜", history...)

	require.Equal(t, []domain.Event{&card.CardNameChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), PreviousName: cardtest.Name(t, "ドラゴン"), Name: cardtest.Name(t, "竜"), CardID: f.id, ChangedByOperatorID: f.operatorID,
	}}, events)
	f.other(t, 21).registerItem(t, "ドラゴン", then(history, events)...)
}

func TestDecideCardRename_RejectsNameUsedByAnotherCard(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)
	history = then(history, f.other(t, 21).registerItem(t, "剣", history...))
	name := cardtest.Name(t, " 剣 ")

	_, err := card.DecideCardRename(evolve(t, card.CardRenameBoundary(f.id, name), history...), card.CardRenameCommand{CardID: f.id, Name: name}, changedAt)

	require.ErrorIs(t, err, card.ErrCardNameAlreadyRegistered)
}

// 比べ方をそろえると同じでも、書き方が違えば変える（使っているのは自分なので重なりにしない）。名前のタグは 1 つにまとまる
func TestDecideCardRename_AcceptsAnotherNotationOfItsOwnName(t *testing.T) {
	f := newFixture(t)

	events := f.rename(t, "ABC", f.registerCreature(t, "ＡＢＣ")...)

	require.Len(t, events, 1)
	require.Equal(t, []domain.Tag{card.CardNameTag(cardtest.Name(t, "ABC")), card.CardNameOwnerTag(f.id)}, events[0].Tags())
}

func TestDecideCardRename_IgnoresTheSameName(t *testing.T) {
	f := newFixture(t)

	events := f.rename(t, "ドラゴン", f.draft(t)...)

	require.Empty(t, events)
}

// 位置は対象のカードの最後の名前のイベントのもの（ほかのカードの名前の変更で、画面の revision を古くしない）。
// 書く版は、読む前に分からない今の名前のタグも、カードがその名前を得たイベントから取る
// （ほかのカードが手放したあとに得た名前でも、手放したイベントの分まで数えた版になる）
func TestCardRenameBoundary_TakesThePositionOfTheCardAndTheVersionOfItsCurrentName(t *testing.T) {
	f := newFixture(t)
	other := f.other(t, 21)
	history := f.draft(t)
	history = then(history, other.registerItem(t, "剣", history...))
	history = then(history, f.rename(t, "竜", history...))
	history = then(history, other.rename(t, "ドラゴン", history...))
	history = then(history, f.rename(t, "炎竜", history...))
	b := card.CardRenameBoundary(other.id, cardtest.Name(t, "槍"))

	loaded := load(b, history...)

	require.Equal(t, cardtest.Name(t, "ドラゴン"), evolve(t, b, history...).Current)
	require.Equal(t, int64(6), b.Position(loaded))
	require.Equal(t, domain.Versions{
		card.CardNameOwnerTag(other.id):            2,
		card.CardNameTag(cardtest.Name(t, "槍")):    0,
		card.CardNameTag(cardtest.Name(t, "剣")):    2,
		card.CardNameTag(cardtest.Name(t, "ドラゴン")): 3,
	}, b.Condition(loaded).Write)
}
