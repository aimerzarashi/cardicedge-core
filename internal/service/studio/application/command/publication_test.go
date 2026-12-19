package command_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb/rdbtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/command"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/input"
)

// 新しく作ったマスタと、それを参照するマスタを、参照する側から先に並べて渡しても、参照される側から先に公開するので 1 回で公開できる
func TestPublicationHandler_PublishesNewMastersTogetherInTheReferenceOrder(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	p := newPublicationTest(t, ctx)
	card, err := p.decks.cards.RegisterCreature(ctx, uniqueCardName())
	require.NoError(t, err)
	otherCard, err := p.decks.cards.RegisterCreature(ctx, uniqueCardName())
	require.NoError(t, err)
	presetDeck, err := p.decks.presetDecks.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	filled, err := p.decks.presetDecks.SetCardCounts(ctx, presetDeck.ID, presetDeck.Revision, []command.CardCountInput{{CardID: card.ID, Count: 3}, {CardID: otherCard.ID, Count: 2}})
	require.NoError(t, err)
	starterSet, err := p.starterSets.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	assigned, err := p.starterSets.handler.SetUnlockPresetDecks(ctx, starterSet.ID, starterSet.Revision, []uuid.UUID{presetDeck.ID})
	require.NoError(t, err)

	results, err := p.handler.Publish(ctx, []command.PublishRequest{
		{Kind: command.MasterKindStarterSet, ID: starterSet.ID, Revision: assigned.Revision},
		{Kind: command.MasterKindPresetDeck, ID: presetDeck.ID, Revision: filled.Revision},
		{Kind: command.MasterKindCard, ID: card.ID, Revision: card.Revision},
		{Kind: command.MasterKindCard, ID: otherCard.ID, Revision: otherCard.Revision},
	})

	require.NoError(t, err)
	ids := make([]uuid.UUID, 0, len(results))
	for _, result := range results {
		require.IsType(t, command.Published{}, result.Outcome)
		ids = append(ids, result.ID)
	}
	require.Equal(t, []uuid.UUID{card.ID, otherCard.ID, presetDeck.ID, starterSet.ID}, ids)
}

// 断った理由ごとに結果を分けて返し、断ったものがあってもほかは公開する
func TestPublicationHandler_ReturnsTheOutcomeOfEachMasterIndependently(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	p := newPublicationTest(t, ctx)
	stale, err := p.decks.cards.RegisterCreature(ctx, uniqueCardName())
	require.NoError(t, err)
	_, renameErr := p.decks.cards.Rename(ctx, stale.ID, stale.Revision, uniqueCardName())
	require.NoError(t, renameErr)
	withoutEffect, err := p.decks.cards.RegisterSpell(ctx, uniqueCardName())
	require.NoError(t, err)
	unknownID := uuid.New()
	deleted, err := p.starterSets.boards.handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	require.NoError(t, p.starterSets.boards.handler.Delete(ctx, deleted.ID, deleted.Revision))
	npcMindset, err := p.starterSets.npcAvatars.npcMindsets.Register(ctx, uniqueRulesName())
	require.NoError(t, err)

	results, err := p.handler.Publish(ctx, []command.PublishRequest{
		{Kind: command.MasterKindCard, ID: stale.ID, Revision: stale.Revision},
		{Kind: command.MasterKindCard, ID: withoutEffect.ID, Revision: withoutEffect.Revision},
		{Kind: command.MasterKindCard, ID: unknownID, Revision: 1},
		{Kind: command.MasterKindBoard, ID: deleted.ID, Revision: deleted.Revision},
		{Kind: command.MasterKindNPCMindset, ID: npcMindset.ID, Revision: npcMindset.Revision},
	})

	require.NoError(t, err)
	outcomes := make(map[uuid.UUID]command.PublishOutcome, len(results))
	for _, result := range results {
		outcomes[result.ID] = result.Outcome
	}
	require.Len(t, outcomes, 5)
	require.Equal(t, command.PublishConflicted{}, outcomes[stale.ID])
	require.Equal(t, command.PublishRefused{Problems: []command.PublishProblem{command.SpellEffectMissing{}}}, outcomes[withoutEffect.ID])
	require.Equal(t, command.PublishTargetNotFound{}, outcomes[unknownID])
	require.Equal(t, command.PublishTargetNotFound{}, outcomes[deleted.ID])
	require.IsType(t, command.Published{}, outcomes[npcMindset.ID])
}

func TestPublicationHandler_RejectsEmptyAndDuplicatedMastersWithoutPublishing(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	p := newPublicationTest(t, ctx)
	card, err := p.decks.cards.RegisterCreature(ctx, uniqueCardName())
	require.NoError(t, err)
	request := command.PublishRequest{Kind: command.MasterKindCard, ID: card.ID, Revision: card.Revision}

	_, emptyErr := p.handler.Publish(ctx, nil)
	_, duplicatedErr := p.handler.Publish(ctx, []command.PublishRequest{request, request})

	require.Equal(t, input.Errors{&input.Required{Field: "masters"}}, emptyErr)
	require.Equal(t, input.Errors{&input.Duplicated{Field: "masters.1.id"}}, duplicatedErr)
	require.False(t, loadCardReference(t, ctx, p.decks.store, card.ID).Published)
}

func TestPublicationHandler_RejectsCallWithoutOperator(t *testing.T) {
	ctx := rdbtest.Tx(t)
	p := newPublicationTest(t, operatorContext(t, ctx))

	_, err := p.handler.Publish(ctx, []command.PublishRequest{{Kind: command.MasterKindCard, ID: uuid.New(), Revision: 1}})

	require.ErrorIs(t, err, command.ErrNotOperator)
}

type publicationTest struct {
	handler     *command.PublicationHandler
	decks       deckTest
	starterSets starterSetTest
}

func newPublicationTest(t *testing.T, ctx context.Context) publicationTest {
	t.Helper()
	starterSets := newStarterSetTest(t, ctx)
	npcAvatars := starterSets.npcAvatars
	decks := npcAvatars.decks
	return publicationTest{
		handler: command.NewPublicationHandler(
			decks.cards, decks.presetDecks, decks.npcDecks, starterSets.boards.handler,
			npcAvatars.npcMindsets, npcAvatars.handler, starterSets.handler,
		),
		decks:       decks,
		starterSets: starterSets,
	}
}
