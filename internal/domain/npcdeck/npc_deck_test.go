package npcdeck_test

import (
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

func TestDecideNPCDeckRegister_MakesAnEmptyDraft(t *testing.T) {
	f := newFixture(t)

	state, event := f.register(t)

	require.Equal(t, &npcdeck.NPCDeckRegisteredEvent{
		EventMeta: domain.NewEventMeta(registeredAt), NPCDeckID: f.id, PublicID: publicID, RegisteredByOperatorID: f.operatorID,
	}, event)
	require.Equal(t, []domain.Tag{npcdeck.NPCDeckSpecTag(f.id), npcdeck.NPCDeckLifecycleTag(f.id)}, event.Tags())
	specVersions := domain.Versions{npcdeck.NPCDeckSpecTag(f.id): 1}
	lifecycleVersions := domain.Versions{npcdeck.NPCDeckLifecycleTag(f.id): 1}
	require.Equal(t, npcdeck.NPCDeck{
		ID: f.id, PublicID: publicID, Cards: map[card.ID]card.DeckQuantity{}, Versions: specVersions, Position: 1,
	}, state)
	require.Equal(t, npcdeck.NPCDeckLifecycle{
		ID: f.id, Status: npcdeck.StatusDraft, Versions: lifecycleVersions, Position: 1,
	}, f.draftLifecycle(t))
}

func TestDecideNPCDeckRegister_RejectsWhenAlreadyRegistered(t *testing.T) {
	f := newFixture(t)
	state, _ := f.register(t)

	_, err := npcdeck.DecideNPCDeckRegister(state, npcdeck.NPCDeckRegisterCommand{PublicID: publicID, RegisteredByOperatorID: f.operatorID}, changedAt)

	require.ErrorIs(t, err, npcdeck.ErrInvalidNPCDeckState)
}

// 変わった分だけを、カードの ID の順に持つ。外すカードは今の枚数だけ引く
func TestDecideNPCDeckSetCardCounts_EmitsTheChangesInCardOrder(t *testing.T) {
	f := newFixture(t)
	registered, _ := f.register(t)
	state := f.setCounts(t, registered, map[int64]int{3: 1, 2: 2})

	next, events := apply(t, state, npcdeck.DecideNPCDeckSetCardCounts, npcdeck.NPCDeckSetCardCountsCommand{
		Set:       map[card.ID]card.DeckQuantity{cardtest.ID(t, 1): f.quantity(t, 2), cardtest.ID(t, 2): f.quantity(t, 2)},
		Remove:    []card.ID{cardtest.ID(t, 3), cardtest.ID(t, 3), cardtest.ID(t, 4)},
		MatchSpec: f.matchSpec, ChangedByOperatorID: f.operatorID,
	})

	require.Equal(t, []domain.Event{&npcdeck.NPCDeckCardCountsChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), NPCDeckID: f.id,
		Changes:             []npcdeck.NPCDeckCardCountChange{{CardID: cardtest.ID(t, 1), Delta: 2}, {CardID: cardtest.ID(t, 3), Delta: -1}},
		ChangedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, map[card.ID]card.DeckQuantity{cardtest.ID(t, 1): f.quantity(t, 2), cardtest.ID(t, 2): f.quantity(t, 2)}, deckOf(t, next).Cards)
}

func TestDecideNPCDeckSetCardCounts_EmitsNothingWhenUnchanged(t *testing.T) {
	f := newFixture(t)
	registered, _ := f.register(t)
	state := f.setCounts(t, registered, map[int64]int{1: 2})

	_, events := apply(t, state, npcdeck.DecideNPCDeckSetCardCounts, npcdeck.NPCDeckSetCardCountsCommand{
		Set: map[card.ID]card.DeckQuantity{cardtest.ID(t, 1): f.quantity(t, 2)}, Remove: []card.ID{cardtest.ID(t, 9)}, MatchSpec: f.matchSpec,
	})

	require.Empty(t, events)
}

func TestDecideNPCDeckSetCardCounts_RejectsInvalidChanges(t *testing.T) {
	f := newFixture(t)
	registered, _ := f.register(t)
	tests := map[string]struct {
		state  npcdeck.NPCDeckState
		set    map[int64]int
		remove []int64
		want   error
	}{
		"set_and_removed":   {state: registered, set: map[int64]int{1: 1}, remove: []int64{1}, want: npcdeck.ErrCardConflict},
		"over_the_total":    {state: registered, set: map[int64]int{1: 3, 2: 3}, want: npcdeck.ErrTotalCountTooLarge},
		"before_registered": {state: npcdeck.NPCDeckSpecInitialState(f.id), set: map[int64]int{1: 1}, want: npcdeck.ErrInvalidNPCDeckState},
		"deleted":           {state: f.deleted(t), set: map[int64]int{1: 1}, want: npcdeck.ErrInvalidNPCDeckState},
		"lifecycle_state":   {state: f.draftLifecycle(t), set: map[int64]int{1: 1}, want: npcdeck.ErrInvalidNPCDeckState},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			set := map[card.ID]card.DeckQuantity{}
			for cardID, value := range tt.set {
				set[cardtest.ID(t, cardID)] = f.quantity(t, value)
			}
			var remove []card.ID
			for _, cardID := range tt.remove {
				remove = append(remove, cardtest.ID(t, cardID))
			}

			_, err := npcdeck.DecideNPCDeckSetCardCounts(tt.state, npcdeck.NPCDeckSetCardCountsCommand{Set: set, Remove: remove, MatchSpec: f.matchSpec}, changedAt)

			require.ErrorIs(t, err, tt.want)
		})
	}
}

// 公開はカードの構成を見ないので、空のデッキも公開できる（合計は使うときに確かめる。2026-12-11 オーナー。core#223）
func TestDecideNPCDeckPublish_PublishesWithoutCheckingTheCards(t *testing.T) {
	f := newFixture(t)

	events, err := npcdeck.DecideNPCDeckPublish(f.draftLifecycle(t), npcdeck.NPCDeckPublishCommand{PublishedByOperatorID: f.operatorID}, changedAt)

	require.NoError(t, err)
	require.Equal(t, []domain.Event{&npcdeck.NPCDeckPublishedEvent{EventMeta: domain.NewEventMeta(changedAt), NPCDeckID: f.id, PublishedByOperatorID: f.operatorID}}, events)
	require.Equal(t, []domain.Tag{npcdeck.NPCDeckLifecycleTag(f.id)}, events[0].Tags())
}

func TestDecideNPCDeckStatus_MovesAndIgnoresTheSameStatus(t *testing.T) {
	f := newFixture(t)
	published := f.publishedLifecycle(t)

	_, republished := apply(t, published, npcdeck.DecideNPCDeckPublish, npcdeck.NPCDeckPublishCommand{})
	retired, retiredEvents := apply(t, published, npcdeck.DecideNPCDeckRetire, npcdeck.NPCDeckRetireCommand{RetiredByOperatorID: f.operatorID})
	_, reretired := apply(t, retired, npcdeck.DecideNPCDeckRetire, npcdeck.NPCDeckRetireCommand{})

	require.Equal(t, npcdeck.StatusPublished, lifecycleStatusOf(t, published))
	require.Empty(t, republished)
	require.Equal(t, []domain.Event{&npcdeck.NPCDeckRetiredEvent{EventMeta: domain.NewEventMeta(changedAt), NPCDeckID: f.id, RetiredByOperatorID: f.operatorID}}, retiredEvents)
	require.Equal(t, npcdeck.StatusRetired, lifecycleStatusOf(t, retired))
	require.Empty(t, reretired)
}

func TestDecideNPCDeckRetire_RejectsDraft(t *testing.T) {
	f := newFixture(t)

	_, err := npcdeck.DecideNPCDeckRetire(f.draftLifecycle(t), npcdeck.NPCDeckRetireCommand{}, changedAt)

	require.ErrorIs(t, err, npcdeck.ErrInvalidStatusTransition)
}

// 公開・使用不可は性能の境界の状態を受け付けない（境界を取り違えた読み方を止める）
func TestDecideNPCDeckStatus_RejectsTheSpecState(t *testing.T) {
	f := newFixture(t)
	registered, _ := f.register(t)

	_, publishErr := npcdeck.DecideNPCDeckPublish(registered, npcdeck.NPCDeckPublishCommand{}, changedAt)
	_, retireErr := npcdeck.DecideNPCDeckRetire(registered, npcdeck.NPCDeckRetireCommand{}, changedAt)

	require.ErrorIs(t, publishErr, npcdeck.ErrInvalidNPCDeckState)
	require.ErrorIs(t, retireErr, npcdeck.ErrInvalidNPCDeckState)
}

// 削除は、性能・ライフサイクルの状態のタグと、名簿の持ち主・今の名前のタグを書く。以後の操作はどちらの境界でも止まる
func TestDecideNPCDeckDelete_DeletesTheDraftAndReleasesItsName(t *testing.T) {
	f := newFixture(t)
	registered, _ := f.register(t)
	lifecycle := f.draftLifecycle(t)
	named := registerName(t, f.id, "火のデッキ")

	events, err := npcdeck.DecideNPCDeckDelete(registered, lifecycle, ownerState(t, f.id, named...), npcdeck.NPCDeckDeleteCommand{DeletedByOperatorID: f.operatorID}, changedAt)

	require.NoError(t, err)
	require.Equal(t, []domain.Event{&npcdeck.NPCDeckDeletedEvent{
		EventMeta: domain.NewEventMeta(changedAt), NPCDeckID: f.id, Name: npcdecktest.Name(t, "火のデッキ"), DeletedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{
		npcdeck.NPCDeckSpecTag(f.id), npcdeck.NPCDeckLifecycleTag(f.id), npcdeck.NPCDeckNameTag(npcdecktest.Name(t, "火のデッキ")), npcdeck.NPCDeckNameOwnerTag(f.id),
	}, events[0].Tags())
	specVersions := domain.Versions{npcdeck.NPCDeckSpecTag(f.id): 2}
	lifecycleVersions := domain.Versions{npcdeck.NPCDeckLifecycleTag(f.id): 2}
	require.Equal(t, npcdeck.DeletedNPCDeck{ID: f.id, Versions: specVersions, Position: 2}, saved(t, registered, events))
	require.Equal(t, npcdeck.DeletedNPCDeck{ID: f.id, Versions: lifecycleVersions, Position: 2}, saved(t, lifecycle, events))
	other := npcdecktest.ID(t, 21)
	_, reuseErr := npcdeck.DecideNPCDeckNameRegister(nameState(t, other, "火のデッキ", append(named, events...)...), npcdeck.NPCDeckNameRegisterCommand{NPCDeckID: other, Name: npcdecktest.Name(t, "火のデッキ")}, changedAt)
	require.NoError(t, reuseErr)
	_, renameErr := npcdeck.DecideNPCDeckNameChange(nameState(t, f.id, "水のデッキ", append(named, events...)...), npcdeck.NPCDeckNameChangeCommand{NPCDeckID: f.id, Name: npcdecktest.Name(t, "水のデッキ")}, changedAt)
	require.ErrorIs(t, renameErr, npcdeck.ErrNPCDeckNotFound)
}

func TestDecideNPCDeckDelete_RejectsNotDraft(t *testing.T) {
	f := newFixture(t)
	named := registerName(t, f.id, "火のデッキ")

	registered, _ := f.register(t)

	_, err := npcdeck.DecideNPCDeckDelete(registered, f.publishedLifecycle(t), ownerState(t, f.id, named...), npcdeck.NPCDeckDeleteCommand{}, changedAt)

	require.ErrorIs(t, err, npcdeck.ErrNotDraft)
}

func (f fixture) deleted(t *testing.T) npcdeck.NPCDeckState {
	t.Helper()
	registered, _ := f.register(t)
	events, err := npcdeck.DecideNPCDeckDelete(registered, f.draftLifecycle(t), ownerState(t, f.id, registerName(t, f.id, "消すデッキ")...), npcdeck.NPCDeckDeleteCommand{}, changedAt)
	require.NoError(t, err)
	return saved(t, registered, events)
}

// 1 回の Load にほかの面・リソースのイベントが並んでも、性能のタグを持つイベントだけを当てる
func TestEvolveNPCDeck_AppliesOnlyEventsWithTheSpecTag(t *testing.T) {
	f := newFixture(t)
	history := f.registerEvents(t)
	history = append(history, &npcdeck.NPCDeckCardCountsChangedEvent{NPCDeckID: f.id, Changes: []npcdeck.NPCDeckCardCountChange{{CardID: cardtest.ID(t, 1), Delta: 2}}})
	history = append(history, &npcdeck.NPCDeckPublishedEvent{NPCDeckID: f.id})
	history = append(history, registerName(t, f.id, "火のデッキ")...)

	state, err := npcdeck.EvolveNPCDeck(npcdeck.NPCDeckSpecInitialState(f.id), recordedEvents(domain.Versions{}, 1, history...))

	require.NoError(t, err)
	versions := domain.Versions{npcdeck.NPCDeckSpecTag(f.id): 2}
	require.Equal(t, npcdeck.NPCDeck{
		ID: f.id, PublicID: publicID, Cards: map[card.ID]card.DeckQuantity{cardtest.ID(t, 1): f.quantity(t, 2)}, Versions: versions, Position: 2,
	}, state)
}

func TestEvolveNPCDeckLifecycle_AppliesOnlyEventsWithTheLifecycleTag(t *testing.T) {
	f := newFixture(t)
	history := f.registerEvents(t)
	history = append(history, &npcdeck.NPCDeckCardCountsChangedEvent{NPCDeckID: f.id, Changes: []npcdeck.NPCDeckCardCountChange{{CardID: cardtest.ID(t, 1), Delta: 2}}})
	history = append(history, &npcdeck.NPCDeckPublishedEvent{NPCDeckID: f.id})
	history = append(history, registerName(t, f.id, "火のデッキ")...)

	state, err := npcdeck.EvolveNPCDeckLifecycle(npcdeck.NPCDeckLifecycleInitialState(f.id), recordedEvents(domain.Versions{}, 1, history...))

	require.NoError(t, err)
	versions := domain.Versions{npcdeck.NPCDeckLifecycleTag(f.id): 2}
	require.Equal(t, npcdeck.NPCDeckLifecycle{ID: f.id, Status: npcdeck.StatusPublished, Versions: versions, Position: 3}, state)
}

func TestNPCDeckNameTag_UsesNormalizedName(t *testing.T) {
	require.Equal(t, npcdeck.NPCDeckNameTag(npcdecktest.Name(t, " abc ")), npcdeck.NPCDeckNameTag(npcdecktest.Name(t, "ＡＢＣ")))
}

func TestDecideNPCDeckNameRegister_RejectsNameInUse(t *testing.T) {
	f := newFixture(t)
	other := npcdecktest.ID(t, 21)
	state := nameState(t, other, "ＡＢＣ", registerName(t, f.id, "abc")...)

	_, err := npcdeck.DecideNPCDeckNameRegister(state, npcdeck.NPCDeckNameRegisterCommand{NPCDeckID: other, Name: npcdecktest.Name(t, "ＡＢＣ")}, changedAt)

	require.ErrorIs(t, err, npcdeck.ErrNameAlreadyRegistered)
}

// 名前を変えると、前の名前は手放され、ほかのNPC のデッキが使える
func TestDecideNPCDeckNameChange_ReleasesThePreviousName(t *testing.T) {
	f := newFixture(t)
	registered := registerName(t, f.id, "火のデッキ")

	events, err := npcdeck.DecideNPCDeckNameChange(nameState(t, f.id, "炎のデッキ", registered...), npcdeck.NPCDeckNameChangeCommand{NPCDeckID: f.id, Name: npcdecktest.Name(t, "炎のデッキ"), ChangedByOperatorID: f.operatorID}, changedAt)

	require.NoError(t, err)
	require.Equal(t, []domain.Event{&npcdeck.NPCDeckNameChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), PreviousName: npcdecktest.Name(t, "火のデッキ"), Name: npcdecktest.Name(t, "炎のデッキ"), NPCDeckID: f.id, ChangedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{npcdeck.NPCDeckNameTag(npcdecktest.Name(t, "火のデッキ")), npcdeck.NPCDeckNameTag(npcdecktest.Name(t, "炎のデッキ")), npcdeck.NPCDeckNameOwnerTag(f.id)}, events[0].Tags())
	other := npcdecktest.ID(t, 21)
	_, reuseErr := npcdeck.DecideNPCDeckNameRegister(nameState(t, other, "火のデッキ", append(registered, events...)...), npcdeck.NPCDeckNameRegisterCommand{NPCDeckID: other, Name: npcdecktest.Name(t, "火のデッキ")}, changedAt)
	require.NoError(t, reuseErr)
}

func TestDecideNPCDeckNameChange_RejectsNameUsedByAnotherNPCDeck(t *testing.T) {
	f := newFixture(t)
	history := append(registerName(t, f.id, "火のデッキ"), registerName(t, npcdecktest.ID(t, 21), "水のデッキ")...)

	_, err := npcdeck.DecideNPCDeckNameChange(nameState(t, f.id, "水のデッキ", history...), npcdeck.NPCDeckNameChangeCommand{NPCDeckID: f.id, Name: npcdecktest.Name(t, "水のデッキ")}, changedAt)

	require.ErrorIs(t, err, npcdeck.ErrNameAlreadyRegistered)
}

func TestDecideNPCDeckNameChange_IgnoresTheSameName(t *testing.T) {
	f := newFixture(t)

	events, err := npcdeck.DecideNPCDeckNameChange(nameState(t, f.id, "火のデッキ", registerName(t, f.id, "火のデッキ")...), npcdeck.NPCDeckNameChangeCommand{NPCDeckID: f.id, Name: npcdecktest.Name(t, "火のデッキ")}, changedAt)

	require.NoError(t, err)
	require.Empty(t, events)
}

func TestDecideNPCDeckNameChange_RejectsNPCDeckNotInTheRoster(t *testing.T) {
	f := newFixture(t)
	other := npcdecktest.ID(t, 21)

	_, err := npcdeck.DecideNPCDeckNameChange(nameState(t, other, "水のデッキ", registerName(t, f.id, "火のデッキ")...), npcdeck.NPCDeckNameChangeCommand{NPCDeckID: other, Name: npcdecktest.Name(t, "水のデッキ")}, changedAt)

	require.ErrorIs(t, err, npcdeck.ErrNPCDeckNotFound)
}

// 名前のタグを読まなくても、今の名前のタグの版は、その名前を得たイベントから取る（削除で今の名前のタグを書くため）
func TestEvolveNPCDeckNameOwner_TakesTheVersionOfItsCurrentName(t *testing.T) {
	f := newFixture(t)
	other := npcdecktest.ID(t, 21)
	history := append(registerName(t, other, "火のデッキ"), registerName(t, f.id, "水のデッキ")...)
	history = append(history, renameName(t, other, "炎のデッキ", history...)...)
	history = append(history, renameName(t, f.id, "火のデッキ", history...)...)

	state := ownerState(t, f.id, history...)

	require.Equal(t, npcdecktest.Name(t, "火のデッキ"), state.Current)
	require.Equal(t, int64(4), state.Position)
	require.Equal(t, domain.Versions{
		npcdeck.NPCDeckNameOwnerTag(f.id):                    2,
		npcdeck.NPCDeckNameTag(npcdecktest.Name(t, "火のデッキ")): 3,
	}, state.Versions)
}

// 保存した payload から同じイベントに戻る（名前は Go の項目名。項目名を変えると保存済みのイベントが読めなくなる）
func TestNPCDeckEvents_PayloadRoundTrips(t *testing.T) {
	f := newFixture(t)
	registered, registeredEvent := f.register(t)
	events := []domain.Event{registeredEvent}
	_, counted := apply(t, registered, npcdeck.DecideNPCDeckSetCardCounts, npcdeck.NPCDeckSetCardCountsCommand{
		Set: map[card.ID]card.DeckQuantity{cardtest.ID(t, 1): f.quantity(t, 3), cardtest.ID(t, 2): f.quantity(t, 2)}, MatchSpec: f.matchSpec, ChangedByOperatorID: f.operatorID,
	})
	events = append(events, counted...)
	published, publishEvents := apply(t, f.draftLifecycle(t), npcdeck.DecideNPCDeckPublish, npcdeck.NPCDeckPublishCommand{PublishedByOperatorID: f.operatorID})
	events = append(events, publishEvents...)
	_, retireEvents := apply(t, published, npcdeck.DecideNPCDeckRetire, npcdeck.NPCDeckRetireCommand{RetiredByOperatorID: f.operatorID})
	events = append(events, retireEvents...)
	named := registerName(t, f.id, "火のデッキ")
	renamed := renameName(t, f.id, "炎のデッキ", named...)
	deleted, err := npcdeck.DecideNPCDeckDelete(registered, f.draftLifecycle(t), ownerState(t, f.id, append(named, renamed...)...), npcdeck.NPCDeckDeleteCommand{DeletedByOperatorID: f.operatorID}, changedAt)
	require.NoError(t, err)
	events = append(append(append(events, named...), renamed...), deleted...)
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
