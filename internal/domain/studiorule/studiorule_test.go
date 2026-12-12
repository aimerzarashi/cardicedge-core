package studiorule_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/studiorule"
)

func TestDecideStudioRuleRegister_RecordsDefaultSpecUnderLifecycleAndBoardSpecTags(t *testing.T) {
	f := newFixture(t)

	event := f.registerEvent(t)

	registered, ok := event.(*studiorule.StudioRuleRegisteredEvent)
	require.True(t, ok)
	require.Equal(t, studiorule.DefaultBoardSpec(), registered.BoardSpec)
	require.Equal(t, publicID, registered.PublicID)
	require.ElementsMatch(t, []domain.Tag{studiorule.StudioRuleLifecycleTag(f.id), studiorule.StudioRuleBoardSpecTag(f.id)}, event.Tags())
}

func TestDecideStudioRuleRegister_RejectsRegisteredRule(t *testing.T) {
	f := newFixture(t)

	_, err := studiorule.DecideStudioRuleRegister(f.boardSpec(t), studiorule.StudioRuleRegisterCommand{PublicID: publicID}, registeredAt)

	require.ErrorIs(t, err, studiorule.ErrInvalidStudioRuleState)
}

func TestDecideStudioRuleChangeBoardSpec_RecordsUnderBoardSpecTagOnly(t *testing.T) {
	f := newFixture(t)
	spec := boardSpecOf(t, 4, 16)

	event := f.changeBoardSpecEvent(t, spec)

	changed, ok := event.(*studiorule.StudioRuleBoardSpecChangedEvent)
	require.True(t, ok)
	require.Equal(t, spec, changed.BoardSpec)
	require.Equal(t, f.operatorID, changed.ChangedByOperatorID)
	require.Equal(t, []domain.Tag{studiorule.StudioRuleBoardSpecTag(f.id)}, event.Tags())
}

func TestDecideStudioRuleChangeBoardSpec_MakesNoEventForSameSpec(t *testing.T) {
	f := newFixture(t)

	events, err := studiorule.DecideStudioRuleChangeBoardSpec(f.boardSpec(t), studiorule.StudioRuleChangeBoardSpecCommand{Spec: studiorule.DefaultBoardSpec(), ChangedByOperatorID: f.operatorID}, changedAt)

	require.NoError(t, err)
	require.Empty(t, events)
}

func TestDecideStudioRuleChangeBoardSpec_RejectsUnregisteredRule(t *testing.T) {
	f := newFixture(t)

	_, err := studiorule.DecideStudioRuleChangeBoardSpec(studiorule.StudioRuleBoardSpecInitialState(f.id), studiorule.StudioRuleChangeBoardSpecCommand{Spec: studiorule.DefaultBoardSpec(), ChangedByOperatorID: f.operatorID}, changedAt)

	require.ErrorIs(t, err, studiorule.ErrInvalidStudioRuleState)
}

func TestEvolveStudioRuleBoardSpec_AppliesChangesAndKeepsLastPosition(t *testing.T) {
	f := newFixture(t)
	spec := boardSpecOf(t, 4, 16)
	events := recordedEvents(1, f.registerEvent(t), f.changeBoardSpecEvent(t, spec))

	state, err := studiorule.EvolveStudioRuleBoardSpec(studiorule.StudioRuleBoardSpecInitialState(f.id), events)

	require.NoError(t, err)
	rule, ok := state.(studiorule.StudioRuleBoardSpec)
	require.True(t, ok)
	require.Equal(t, spec, rule.Spec)
	require.Equal(t, publicID, rule.PublicID)
	require.Equal(t, int64(2), rule.Position)
	require.Equal(t, domain.Versions{studiorule.StudioRuleBoardSpecTag(f.id): 2}, rule.Versions)
}

func TestEvolveStudioRuleBoardSpec_RejectsChangeBeforeRegister(t *testing.T) {
	f := newFixture(t)
	events := recordedEvents(2, f.changeBoardSpecEvent(t, boardSpecOf(t, 4, 16)))

	_, err := studiorule.EvolveStudioRuleBoardSpec(studiorule.StudioRuleBoardSpecInitialState(f.id), events)

	require.ErrorIs(t, err, studiorule.ErrInvalidStudioRuleState)
}

func TestStudioRuleEvents_PayloadRoundTrips(t *testing.T) {
	f := newFixture(t)
	name, err := studiorule.NewName("デフォルト")
	require.NoError(t, err)
	nameState, err := studiorule.EvolveStudioRuleName(name, nil)
	require.NoError(t, err)
	named, err := studiorule.DecideStudioRuleNameRegister(nameState, studiorule.StudioRuleNameRegisterCommand{StudioRuleID: f.id, Name: name}, registeredAt)
	require.NoError(t, err)
	events := append([]domain.Event{f.registerEvent(t), f.changeBoardSpecEvent(t, boardSpecOf(t, 4, 16))}, named...)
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
