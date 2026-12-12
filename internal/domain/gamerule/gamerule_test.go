package gamerule_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/gamerule"
)

func TestDecideGameRuleRegister_RecordsDefaultSpecsUnderLifecycleAndBothSpecTags(t *testing.T) {
	f := newFixture(t)

	event := f.registerEvent(t)

	registered, ok := event.(*gamerule.GameRuleRegisteredEvent)
	require.True(t, ok)
	require.Equal(t, gamerule.DefaultPlayerSpec(), registered.PlayerSpec)
	require.True(t, gamerule.DefaultMatchSpec().Equal(registered.MatchSpec))
	require.Equal(t, publicID, registered.PublicID)
	require.ElementsMatch(t, []domain.Tag{gamerule.GameRuleLifecycleTag(f.id), gamerule.GameRulePlayerSpecTag(f.id), gamerule.GameRuleMatchSpecTag(f.id)}, event.Tags())
}

func TestDecideGameRuleRegister_RejectsRegisteredRule(t *testing.T) {
	f := newFixture(t)

	_, err := gamerule.DecideGameRuleRegister(f.playerSpec(t), gamerule.GameRuleRegisterCommand{PublicID: publicID}, registeredAt)

	require.ErrorIs(t, err, gamerule.ErrInvalidGameRuleState)
}

func TestDecideGameRuleChangePlayerSpec_RecordsUnderPlayerSpecTagOnly(t *testing.T) {
	f := newFixture(t)

	event := f.changePlayerSpecEvent(t, 3)

	changed, ok := event.(*gamerule.GameRulePlayerSpecChangedEvent)
	require.True(t, ok)
	require.Equal(t, 3, changed.PlayerSpec.MaxDecks.Int())
	require.Equal(t, f.operatorID, changed.ChangedByOperatorID)
	require.Equal(t, []domain.Tag{gamerule.GameRulePlayerSpecTag(f.id)}, event.Tags())
}

func TestDecideGameRuleChangePlayerSpec_MakesNoEventForSameSpec(t *testing.T) {
	f := newFixture(t)

	events, err := gamerule.DecideGameRuleChangePlayerSpec(f.playerSpec(t), gamerule.GameRuleChangePlayerSpecCommand{Spec: gamerule.DefaultPlayerSpec(), ChangedByOperatorID: f.operatorID}, changedAt)

	require.NoError(t, err)
	require.Empty(t, events)
}

func TestDecideGameRuleChangePlayerSpec_RejectsUnregisteredRule(t *testing.T) {
	f := newFixture(t)

	_, err := gamerule.DecideGameRuleChangePlayerSpec(gamerule.GameRulePlayerSpecInitialState(f.id), gamerule.GameRuleChangePlayerSpecCommand{Spec: gamerule.DefaultPlayerSpec(), ChangedByOperatorID: f.operatorID}, changedAt)

	require.ErrorIs(t, err, gamerule.ErrInvalidGameRuleState)
}

func TestDecideGameRuleChangeMatchSpec_RecordsUnderMatchSpecTagOnly(t *testing.T) {
	f := newFixture(t)

	event := f.changeMatchSpecEvent(t, 7)

	changed, ok := event.(*gamerule.GameRuleMatchSpecChangedEvent)
	require.True(t, ok)
	require.Equal(t, 7, changed.MatchSpec.MaxHandCards.Int())
	require.Equal(t, f.operatorID, changed.ChangedByOperatorID)
	require.Equal(t, []domain.Tag{gamerule.GameRuleMatchSpecTag(f.id)}, event.Tags())
}

func TestDecideGameRuleChangeMatchSpec_MakesNoEventForSameSpec(t *testing.T) {
	f := newFixture(t)

	events, err := gamerule.DecideGameRuleChangeMatchSpec(f.matchSpec(t), gamerule.GameRuleChangeMatchSpecCommand{Spec: gamerule.DefaultMatchSpec(), ChangedByOperatorID: f.operatorID}, changedAt)

	require.NoError(t, err)
	require.Empty(t, events)
}

func TestDecideGameRuleChangeMatchSpec_RejectsPlayerSpecState(t *testing.T) {
	f := newFixture(t)

	_, err := gamerule.DecideGameRuleChangeMatchSpec(f.playerSpec(t), gamerule.GameRuleChangeMatchSpecCommand{Spec: gamerule.DefaultMatchSpec(), ChangedByOperatorID: f.operatorID}, changedAt)

	require.ErrorIs(t, err, gamerule.ErrInvalidGameRuleState)
}

func TestEvolveGameRulePlayerSpec_AppliesOnlyEventsWithPlayerSpecTag(t *testing.T) {
	f := newFixture(t)
	events := recordedEvents(domain.Versions{}, 1, f.registerEvent(t), f.changePlayerSpecEvent(t, 3), f.changeMatchSpecEvent(t, 7))

	state, err := gamerule.EvolveGameRulePlayerSpec(gamerule.GameRulePlayerSpecInitialState(f.id), events)

	require.NoError(t, err)
	rule, ok := state.(gamerule.GameRulePlayerSpec)
	require.True(t, ok)
	require.Equal(t, 3, rule.Spec.MaxDecks.Int())
	require.Equal(t, publicID, rule.PublicID)
	require.Equal(t, int64(2), rule.Position)
	require.Equal(t, domain.Versions{gamerule.GameRulePlayerSpecTag(f.id): 2}, rule.Versions)
}

func TestEvolveGameRuleMatchSpec_AppliesOnlyEventsWithMatchSpecTag(t *testing.T) {
	f := newFixture(t)
	events := recordedEvents(domain.Versions{}, 1, f.registerEvent(t), f.changeMatchSpecEvent(t, 7), f.changePlayerSpecEvent(t, 3))

	state, err := gamerule.EvolveGameRuleMatchSpec(gamerule.GameRuleMatchSpecInitialState(f.id), events)

	require.NoError(t, err)
	rule, ok := state.(gamerule.GameRuleMatchSpec)
	require.True(t, ok)
	require.Equal(t, 7, rule.Spec.MaxHandCards.Int())
	require.Equal(t, int64(2), rule.Position)
	require.Equal(t, domain.Versions{gamerule.GameRuleMatchSpecTag(f.id): 2}, rule.Versions)
}

func TestEvolveGameRulePlayerSpec_RejectsChangeBeforeRegister(t *testing.T) {
	f := newFixture(t)
	events := recordedEvents(domain.Versions{}, 2, f.changePlayerSpecEvent(t, 3))

	_, err := gamerule.EvolveGameRulePlayerSpec(gamerule.GameRulePlayerSpecInitialState(f.id), events)

	require.ErrorIs(t, err, gamerule.ErrInvalidGameRuleState)
}

func TestNewMatchSpec_RejectsCrossFieldViolations(t *testing.T) {
	tests := []struct {
		name   string
		change func(t *testing.T, spec *gamerule.MatchSpec)
		want   error
	}{
		{
			name: "max_players_below_min_players",
			change: func(t *testing.T, spec *gamerule.MatchSpec) {
				minPlayers, err := gamerule.NewMinPlayers(5)
				require.NoError(t, err)
				spec.MinPlayers = minPlayers
			},
			want: gamerule.ErrMaxPlayersBelowMinPlayers,
		},
		{
			name: "starting_hand_cards_above_max_hand_cards",
			change: func(t *testing.T, spec *gamerule.MatchSpec) {
				maxHandCards, err := gamerule.NewMaxHandCards(4)
				require.NoError(t, err)
				spec.MaxHandCards = maxHandCards
			},
			want: gamerule.ErrStartingHandCardsAboveMaxHandCards,
		},
		{
			name: "starting_hand_cards_above_deck_total_count",
			change: func(t *testing.T, spec *gamerule.MatchSpec) {
				startingHandCards, err := gamerule.NewStartingHandCards(41)
				require.NoError(t, err)
				spec.StartingHandCards = startingHandCards
				maxHandCards, err := gamerule.NewMaxHandCards(50)
				require.NoError(t, err)
				spec.MaxHandCards = maxHandCards
			},
			want: gamerule.ErrStartingHandCardsAboveDeckTotalCount,
		},
		{
			name: "empty_chain_multipliers",
			change: func(_ *testing.T, spec *gamerule.MatchSpec) {
				spec.ChainMultipliers = nil
			},
			want: gamerule.ErrChainMultipliersEmpty,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			spec := gamerule.DefaultMatchSpec()
			tt.change(t, &spec)

			_, err := gamerule.NewMatchSpec(spec)

			require.ErrorIs(t, err, tt.want)
		})
	}
}

func TestNewMatchSpec_AcceptsEqualBounds(t *testing.T) {
	spec := gamerule.DefaultMatchSpec()
	maxPlayers, err := gamerule.NewMaxPlayers(spec.MinPlayers.Int())
	require.NoError(t, err)
	spec.MaxPlayers = maxPlayers
	maxHandCards, err := gamerule.NewMaxHandCards(spec.StartingHandCards.Int())
	require.NoError(t, err)
	spec.MaxHandCards = maxHandCards

	_, err = gamerule.NewMatchSpec(spec)

	require.NoError(t, err)
}

func TestGameRuleEvents_PayloadRoundTrips(t *testing.T) {
	f := newFixture(t)
	name, err := gamerule.NewName("デフォルト")
	require.NoError(t, err)
	nameState, err := gamerule.EvolveGameRuleName(name, nil)
	require.NoError(t, err)
	named, err := gamerule.DecideGameRuleNameRegister(nameState, gamerule.GameRuleNameRegisterCommand{GameRuleID: f.id, Name: name}, registeredAt)
	require.NoError(t, err)
	events := append([]domain.Event{f.registerEvent(t), f.changePlayerSpecEvent(t, 3), f.changeMatchSpecEvent(t, 7)}, named...)
	decoders := map[domain.EventName]domain.EventDecoder{}
	for _, def := range gamerule.Types().EventTypes {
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
