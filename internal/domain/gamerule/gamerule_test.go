package gamerule_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/gamerule"
)

func TestDecideGameRuleRegister_RecordsDefaultSpecsAndTheName(t *testing.T) {
	f := newFixture(t)

	events := f.register(t, "デフォルト")

	require.Equal(t, []domain.Event{
		&gamerule.GameRuleRegisteredEvent{
			EventMeta: domain.NewEventMeta(registeredAt), GameRuleID: f.id, PublicID: publicID,
			PlayerSpec: gamerule.DefaultPlayerSpec(), MatchSpec: gamerule.DefaultMatchSpec(),
		},
		&gamerule.GameRuleNameRegisteredEvent{EventMeta: domain.NewEventMeta(registeredAt), Name: name(t, "デフォルト"), GameRuleID: f.id},
	}, events)
}

func TestDecideGameRuleRegister_TagsTheRuleWithLifecycleAndBothSpecs(t *testing.T) {
	f := newFixture(t)

	events := f.registered(t)

	require.ElementsMatch(
		t,
		[]domain.Tag{gamerule.GameRuleLifecycleTag(f.id), gamerule.GameRulePlayerSpecTag(f.id), gamerule.GameRuleMatchSpecTag(f.id)},
		events[0].WriteTags(),
	)
	require.Equal(t, []domain.Tag{gamerule.GameRuleNameTag(name(t, "デフォルト"))}, events[1].WriteTags())
}

// 発行した ID のルールがもう登録されているのは、ID の使い回し（コードの誤り）
func TestDecideGameRuleRegister_RejectsWhenAlreadyRegistered(t *testing.T) {
	f := newFixture(t)
	ruleName := name(t, "別の名前")

	_, err := gamerule.DecideGameRuleRegister(
		evolve(t, gamerule.GameRuleRegisterBoundary(f.id, ruleName), f.registered(t)...),
		gamerule.GameRuleRegisterCommand{GameRuleID: f.id, PublicID: publicID, Name: ruleName},
		registeredAt,
	)

	require.ErrorIs(t, err, gamerule.ErrInvalidGameRuleState)
}

// 名前はすべてのルールの中で一意で、正規化した名前で比べる
func TestDecideGameRuleRegister_RejectsNameInUse(t *testing.T) {
	f := newFixture(t)
	other := f.other(t, 8)
	ruleName := name(t, "ＡＢＣ")

	_, err := gamerule.DecideGameRuleRegister(
		evolve(t, gamerule.GameRuleRegisterBoundary(other.id, ruleName), f.register(t, "abc")...),
		gamerule.GameRuleRegisterCommand{GameRuleID: other.id, PublicID: publicID, Name: ruleName},
		registeredAt,
	)

	require.ErrorIs(t, err, gamerule.ErrGameRuleNameAlreadyRegistered)
}

func TestDecideGameRuleChangePlayerSpec_RecordsUnderPlayerSpecTagOnly(t *testing.T) {
	f := newFixture(t)
	cmd := f.playerSpecCommand(t, 3)

	events := f.changePlayerSpec(t, cmd, f.registered(t)...)

	require.Equal(t, []domain.Event{&gamerule.GameRulePlayerSpecChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), GameRuleID: f.id, PlayerSpec: cmd.Spec, ChangedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{gamerule.GameRulePlayerSpecTag(f.id)}, events[0].WriteTags())
}

func TestDecideGameRuleChangePlayerSpec_MakesNoEventForSameSpec(t *testing.T) {
	f := newFixture(t)
	cmd := gamerule.GameRuleChangePlayerSpecCommand{GameRuleID: f.id, Spec: gamerule.DefaultPlayerSpec(), ChangedByOperatorID: f.operatorID}

	events := f.changePlayerSpec(t, cmd, f.registered(t)...)

	require.Empty(t, events)
}

func TestDecideGameRuleChangePlayerSpec_ComparesWithTheLatestChange(t *testing.T) {
	f := newFixture(t)
	history := f.registered(t)
	cmd := f.playerSpecCommand(t, 3)
	history = then(history, f.changePlayerSpec(t, cmd, history...))

	events := f.changePlayerSpec(t, cmd, history...)

	require.Empty(t, events)
}

func TestGameRuleChangePlayerSpecBoundary_RejectsUnregisteredRule(t *testing.T) {
	f := newFixture(t)
	b := gamerule.GameRuleChangePlayerSpecBoundary(f.id)

	_, err := b.Evolve(nil)

	require.ErrorIs(t, err, gamerule.ErrGameRuleNotFound)
}

func TestDecideGameRuleChangeMatchSpec_RecordsUnderMatchSpecTagOnly(t *testing.T) {
	f := newFixture(t)
	cmd := f.matchSpecCommand(t, 7)

	events := f.changeMatchSpec(t, cmd, f.registered(t)...)

	require.Equal(t, []domain.Event{&gamerule.GameRuleMatchSpecChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), GameRuleID: f.id, MatchSpec: cmd.Spec, ChangedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{gamerule.GameRuleMatchSpecTag(f.id)}, events[0].WriteTags())
}

func TestDecideGameRuleChangeMatchSpec_MakesNoEventForSameSpec(t *testing.T) {
	f := newFixture(t)
	cmd := gamerule.GameRuleChangeMatchSpecCommand{GameRuleID: f.id, Spec: gamerule.DefaultMatchSpec(), ChangedByOperatorID: f.operatorID}

	events := f.changeMatchSpec(t, cmd, f.registered(t)...)

	require.Empty(t, events)
}

func TestGameRuleChangeMatchSpecBoundary_RejectsUnregisteredRule(t *testing.T) {
	f := newFixture(t)
	b := gamerule.GameRuleChangeMatchSpecBoundary(f.id)

	_, err := b.Evolve(nil)

	require.ErrorIs(t, err, gamerule.ErrGameRuleNotFound)
}

// spec ごとにタグを分けるので、ほかの spec の変更は読まず、画面の revision と比べる位置も動かさない
func TestGameRuleChangeMatchSpecBoundary_IgnoresPlayerSpecChanges(t *testing.T) {
	f := newFixture(t)
	history := f.registered(t)
	history = then(history, f.changePlayerSpec(t, f.playerSpecCommand(t, 3), history...))
	b := gamerule.GameRuleChangeMatchSpecBoundary(f.id)
	events := load(b, history...)

	state, err := b.Evolve(events)

	require.NoError(t, err)
	require.True(t, gamerule.DefaultMatchSpec().Equal(state.Spec))
	require.Equal(t, int64(1), b.Position(events))
}

func TestGameRuleChangePlayerSpecBoundary_PositionIsTheLastPlayerSpecChange(t *testing.T) {
	f := newFixture(t)
	history := f.registered(t)
	history = then(history, f.changePlayerSpec(t, f.playerSpecCommand(t, 3), history...))
	history = then(history, f.changeMatchSpec(t, f.matchSpecCommand(t, 7), history...))
	b := gamerule.GameRuleChangePlayerSpecBoundary(f.id)

	state, err := b.Evolve(load(b, history...))

	require.NoError(t, err)
	require.Equal(t, 3, state.Spec.MaxDecks.Int())
	require.Equal(t, int64(3), b.Position(load(b, history...)))
}

func TestEvolveGameRuleMatchSpecRead_ReadsTheLatestMatchSpec(t *testing.T) {
	f := newFixture(t)
	history := f.registered(t)
	history = then(history, f.changeMatchSpec(t, f.matchSpecCommand(t, 7), history...))

	state, err := gamerule.EvolveGameRuleMatchSpecRead(f.id, loadTags([]domain.Tag{gamerule.GameRuleMatchSpecTag(f.id)}, history...))

	require.NoError(t, err)
	require.Equal(t, 7, state.Spec.MaxHandCards.Int())
}

func TestEvolveGameRuleMatchSpecRead_RejectsUnregisteredRule(t *testing.T) {
	f := newFixture(t)

	_, err := gamerule.EvolveGameRuleMatchSpecRead(f.id, nil)

	require.ErrorIs(t, err, gamerule.ErrGameRuleNotFound)
}

func TestEvolveGameRuleNameUser_FindsTheRuleByNormalizedName(t *testing.T) {
	f := newFixture(t)
	searched := name(t, "ＡＢＣ")

	state, err := gamerule.EvolveGameRuleNameUser(searched, loadTags([]domain.Tag{gamerule.GameRuleNameTag(searched)}, f.register(t, "abc")...))

	require.NoError(t, err)
	require.Equal(t, gamerule.GameRuleNameUserState{GameRuleID: f.id, Used: true}, state)
}

func TestEvolveGameRuleNameUser_ReportsUnusedName(t *testing.T) {
	f := newFixture(t)
	searched := name(t, "ほかの名前")

	state, err := gamerule.EvolveGameRuleNameUser(searched, loadTags([]domain.Tag{gamerule.GameRuleNameTag(searched)}, f.registered(t)...))

	require.NoError(t, err)
	require.False(t, state.Used)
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
	history := f.registered(t)
	events := then(history, f.changePlayerSpec(t, f.playerSpecCommand(t, 3), history...))
	events = then(events, f.changeMatchSpec(t, f.matchSpecCommand(t, 7), events...))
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
