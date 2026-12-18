package studiorule_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/studiorule"
)

func TestDecideStudioRuleRegister_RecordsDefaultSpecAndTheName(t *testing.T) {
	f := newFixture(t)

	events := f.register(t, "デフォルト")

	require.Equal(t, []domain.Event{
		&studiorule.StudioRuleRegisteredEvent{
			EventMeta: domain.NewEventMeta(registeredAt), StudioRuleID: f.id, PublicID: publicID, BoardSpec: studiorule.DefaultBoardSpec(),
		},
		&studiorule.StudioRuleNameRegisteredEvent{EventMeta: domain.NewEventMeta(registeredAt), Name: name(t, "デフォルト"), StudioRuleID: f.id},
	}, events)
}

func TestDecideStudioRuleRegister_TagsTheRuleWithLifecycleAndBoardSpec(t *testing.T) {
	f := newFixture(t)

	events := f.registered(t)

	require.ElementsMatch(
		t,
		[]domain.Tag{studiorule.StudioRuleLifecycleTag(f.id), studiorule.StudioRuleBoardSpecTag(f.id)},
		events[0].WriteTags(),
	)
	require.Equal(t, []domain.Tag{studiorule.StudioRuleNameTag(name(t, "デフォルト"))}, events[1].WriteTags())
}

// 発行した ID のルールがもう登録されているのは、ID の使い回し（コードの誤り）
func TestDecideStudioRuleRegister_RejectsWhenAlreadyRegistered(t *testing.T) {
	f := newFixture(t)
	ruleName := name(t, "別の名前")

	_, err := studiorule.DecideStudioRuleRegister(
		evolve(t, studiorule.StudioRuleRegisterBoundary(f.id, ruleName), f.registered(t)...),
		studiorule.StudioRuleRegisterCommand{StudioRuleID: f.id, PublicID: publicID, Name: ruleName},
		registeredAt,
	)

	require.ErrorIs(t, err, studiorule.ErrInvalidStudioRuleState)
}

// 名前はすべてのルールの中で一意で、正規化した名前で比べる
func TestDecideStudioRuleRegister_RejectsNameInUse(t *testing.T) {
	f := newFixture(t)
	other := f.other(t, 8)
	ruleName := name(t, "ＡＢＣ")

	_, err := studiorule.DecideStudioRuleRegister(
		evolve(t, studiorule.StudioRuleRegisterBoundary(other.id, ruleName), f.register(t, "abc")...),
		studiorule.StudioRuleRegisterCommand{StudioRuleID: other.id, PublicID: publicID, Name: ruleName},
		registeredAt,
	)

	require.ErrorIs(t, err, studiorule.ErrStudioRuleNameAlreadyRegistered)
}

func TestDecideStudioRuleChangeBoardSpec_RecordsUnderBoardSpecTagOnly(t *testing.T) {
	f := newFixture(t)
	cmd := f.boardSpecCommand(t, 4, 16)

	events := f.changeBoardSpec(t, cmd, f.registered(t)...)

	require.Equal(t, []domain.Event{&studiorule.StudioRuleBoardSpecChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), StudioRuleID: f.id, BoardSpec: cmd.Spec, ChangedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{studiorule.StudioRuleBoardSpecTag(f.id)}, events[0].WriteTags())
}

func TestDecideStudioRuleChangeBoardSpec_MakesNoEventForSameSpec(t *testing.T) {
	f := newFixture(t)
	cmd := studiorule.StudioRuleChangeBoardSpecCommand{
		StudioRuleID: f.id, Spec: studiorule.DefaultBoardSpec(), ChangedByOperatorID: f.operatorID,
	}

	events := f.changeBoardSpec(t, cmd, f.registered(t)...)

	require.Empty(t, events)
}

func TestDecideStudioRuleChangeBoardSpec_ComparesWithTheLatestChange(t *testing.T) {
	f := newFixture(t)
	history := f.registered(t)
	cmd := f.boardSpecCommand(t, 4, 16)
	history = then(history, f.changeBoardSpec(t, cmd, history...))

	events := f.changeBoardSpec(t, cmd, history...)

	require.Empty(t, events)
}

func TestStudioRuleChangeBoardSpecBoundary_RejectsUnregisteredRule(t *testing.T) {
	f := newFixture(t)
	b := studiorule.StudioRuleChangeBoardSpecBoundary(f.id)

	_, err := b.Evolve(nil)

	require.ErrorIs(t, err, studiorule.ErrStudioRuleNotFound)
}

func TestStudioRuleChangeBoardSpecBoundary_PositionIsTheLastBoardSpecChange(t *testing.T) {
	f := newFixture(t)
	history := f.registered(t)
	history = then(history, f.changeBoardSpec(t, f.boardSpecCommand(t, 4, 16), history...))
	b := studiorule.StudioRuleChangeBoardSpecBoundary(f.id)

	state, err := b.Evolve(load(b, history...))

	require.NoError(t, err)
	require.Equal(t, boardSpecOf(t, 4, 16), state.Spec)
	require.Equal(t, int64(3), b.Position(load(b, history...)))
}

func TestEvolveStudioRuleBoardSpecRead_ReadsTheLatestBoardSpec(t *testing.T) {
	f := newFixture(t)
	history := f.registered(t)
	history = then(history, f.changeBoardSpec(t, f.boardSpecCommand(t, 4, 16), history...))

	state, err := studiorule.EvolveStudioRuleBoardSpecRead(f.id, loadTags([]domain.Tag{studiorule.StudioRuleBoardSpecTag(f.id)}, history...))

	require.NoError(t, err)
	require.Equal(t, boardSpecOf(t, 4, 16), state.Spec)
}

func TestEvolveStudioRuleBoardSpecRead_RejectsUnregisteredRule(t *testing.T) {
	f := newFixture(t)

	_, err := studiorule.EvolveStudioRuleBoardSpecRead(f.id, nil)

	require.ErrorIs(t, err, studiorule.ErrStudioRuleNotFound)
}

func TestEvolveStudioRuleNameUser_FindsTheRuleByNormalizedName(t *testing.T) {
	f := newFixture(t)
	searched := name(t, "ＡＢＣ")

	state, err := studiorule.EvolveStudioRuleNameUser(searched, loadTags([]domain.Tag{studiorule.StudioRuleNameTag(searched)}, f.register(t, "abc")...))

	require.NoError(t, err)
	require.Equal(t, studiorule.StudioRuleNameUserState{StudioRuleID: f.id, Used: true}, state)
}

func TestEvolveStudioRuleNameUser_ReportsUnusedName(t *testing.T) {
	f := newFixture(t)
	searched := name(t, "ほかの名前")

	state, err := studiorule.EvolveStudioRuleNameUser(searched, loadTags([]domain.Tag{studiorule.StudioRuleNameTag(searched)}, f.registered(t)...))

	require.NoError(t, err)
	require.False(t, state.Used)
}

func TestStudioRuleEvents_PayloadRoundTrips(t *testing.T) {
	f := newFixture(t)
	history := f.registered(t)
	events := then(history, f.changeBoardSpec(t, f.boardSpecCommand(t, 4, 16), history...))
	decoders := map[domain.EventName]domain.EventDecoder{}
	for _, def := range studiorule.Types().EventTypes {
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
