package grantdeck_test

import (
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

func TestDecideGrantDeckRegister_MakesAnEmptyDraft(t *testing.T) {
	f := newFixture(t)

	state, event := f.register(t)

	require.Equal(t, &grantdeck.GrantDeckRegisteredEvent{
		EventMeta: domain.NewEventMeta(registeredAt), GrantDeckID: f.id, PublicID: publicID, RegisteredByOperatorID: f.operatorID,
	}, event)
	require.Equal(t, []domain.Tag{grantdeck.GrantDeckSpecTag(f.id), grantdeck.GrantDeckLifecycleTag(f.id)}, event.Tags())
	specVersions := domain.Versions{grantdeck.GrantDeckSpecTag(f.id): 1}
	lifecycleVersions := domain.Versions{grantdeck.GrantDeckLifecycleTag(f.id): 1}
	require.Equal(t, grantdeck.GrantDeck{
		ID: f.id, PublicID: publicID, Cards: map[card.ID]card.DeckQuantity{}, Versions: specVersions, Position: 1,
	}, state)
	require.Equal(t, grantdeck.GrantDeckLifecycle{
		ID: f.id, Status: grantdeck.StatusDraft, Versions: lifecycleVersions, Position: 1,
	}, f.draftLifecycle(t))
}

func TestDecideGrantDeckRegister_RejectsWhenAlreadyRegistered(t *testing.T) {
	f := newFixture(t)
	state, _ := f.register(t)

	_, err := grantdeck.DecideGrantDeckRegister(state, grantdeck.GrantDeckRegisterCommand{PublicID: publicID, RegisteredByOperatorID: f.operatorID}, changedAt)

	require.ErrorIs(t, err, grantdeck.ErrInvalidGrantDeckState)
}

// 変わった分だけを、カードの ID の順に持つ。外すカードは今の枚数だけ引く
func TestDecideGrantDeckSetCardCounts_EmitsTheChangesInCardOrder(t *testing.T) {
	f := newFixture(t)
	registered, _ := f.register(t)
	state := f.setCounts(t, registered, map[int64]int{3: 1, 2: 2})

	next, events := apply(t, state, grantdeck.DecideGrantDeckSetCardCounts, grantdeck.GrantDeckSetCardCountsCommand{
		Set:       map[card.ID]card.DeckQuantity{cardtest.ID(t, 1): f.quantity(t, 2), cardtest.ID(t, 2): f.quantity(t, 2)},
		Remove:    []card.ID{cardtest.ID(t, 3), cardtest.ID(t, 3), cardtest.ID(t, 4)},
		MatchSpec: f.matchSpec, ChangedByOperatorID: f.operatorID,
	})

	require.Equal(t, []domain.Event{&grantdeck.GrantDeckCardCountsChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), GrantDeckID: f.id,
		Changes:             []grantdeck.GrantDeckCardCountChange{{CardID: cardtest.ID(t, 1), Delta: 2}, {CardID: cardtest.ID(t, 3), Delta: -1}},
		ChangedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, map[card.ID]card.DeckQuantity{cardtest.ID(t, 1): f.quantity(t, 2), cardtest.ID(t, 2): f.quantity(t, 2)}, deckOf(t, next).Cards)
}

func TestDecideGrantDeckSetCardCounts_EmitsNothingWhenUnchanged(t *testing.T) {
	f := newFixture(t)
	registered, _ := f.register(t)
	state := f.setCounts(t, registered, map[int64]int{1: 2})

	_, events := apply(t, state, grantdeck.DecideGrantDeckSetCardCounts, grantdeck.GrantDeckSetCardCountsCommand{
		Set: map[card.ID]card.DeckQuantity{cardtest.ID(t, 1): f.quantity(t, 2)}, Remove: []card.ID{cardtest.ID(t, 9)}, MatchSpec: f.matchSpec,
	})

	require.Empty(t, events)
}

func TestDecideGrantDeckSetCardCounts_RejectsInvalidChanges(t *testing.T) {
	f := newFixture(t)
	registered, _ := f.register(t)
	tests := map[string]struct {
		state  grantdeck.GrantDeckState
		set    map[int64]int
		remove []int64
		want   error
	}{
		"set_and_removed":   {state: registered, set: map[int64]int{1: 1}, remove: []int64{1}, want: grantdeck.ErrCardConflict},
		"over_the_total":    {state: registered, set: map[int64]int{1: 3, 2: 3}, want: grantdeck.ErrTotalCountTooLarge},
		"before_registered": {state: grantdeck.GrantDeckSpecInitialState(f.id), set: map[int64]int{1: 1}, want: grantdeck.ErrInvalidGrantDeckState},
		"deleted":           {state: f.deleted(t), set: map[int64]int{1: 1}, want: grantdeck.ErrInvalidGrantDeckState},
		"lifecycle_state":   {state: f.draftLifecycle(t), set: map[int64]int{1: 1}, want: grantdeck.ErrInvalidGrantDeckState},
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

			_, err := grantdeck.DecideGrantDeckSetCardCounts(tt.state, grantdeck.GrantDeckSetCardCountsCommand{Set: set, Remove: remove, MatchSpec: f.matchSpec}, changedAt)

			require.ErrorIs(t, err, tt.want)
		})
	}
}

// 公開はカードの構成を見ないので、空のデッキも公開できる（合計は使うときに確かめる。2026-12-11 オーナー。core#223）
func TestDecideGrantDeckPublish_PublishesWithoutCheckingTheCards(t *testing.T) {
	f := newFixture(t)

	events, err := grantdeck.DecideGrantDeckPublish(f.draftLifecycle(t), grantdeck.GrantDeckPublishCommand{PublishedByOperatorID: f.operatorID}, changedAt)

	require.NoError(t, err)
	require.Equal(t, []domain.Event{&grantdeck.GrantDeckPublishedEvent{EventMeta: domain.NewEventMeta(changedAt), GrantDeckID: f.id, PublishedByOperatorID: f.operatorID}}, events)
	require.Equal(t, []domain.Tag{grantdeck.GrantDeckLifecycleTag(f.id)}, events[0].Tags())
}

func TestDecideGrantDeckStatus_MovesAndIgnoresTheSameStatus(t *testing.T) {
	f := newFixture(t)
	published := f.publishedLifecycle(t)

	_, republished := apply(t, published, grantdeck.DecideGrantDeckPublish, grantdeck.GrantDeckPublishCommand{})
	retired, retiredEvents := apply(t, published, grantdeck.DecideGrantDeckRetire, grantdeck.GrantDeckRetireCommand{RetiredByOperatorID: f.operatorID})
	_, reretired := apply(t, retired, grantdeck.DecideGrantDeckRetire, grantdeck.GrantDeckRetireCommand{})

	require.Equal(t, grantdeck.StatusPublished, lifecycleStatusOf(t, published))
	require.Empty(t, republished)
	require.Equal(t, []domain.Event{&grantdeck.GrantDeckRetiredEvent{EventMeta: domain.NewEventMeta(changedAt), GrantDeckID: f.id, RetiredByOperatorID: f.operatorID}}, retiredEvents)
	require.Equal(t, grantdeck.StatusRetired, lifecycleStatusOf(t, retired))
	require.Empty(t, reretired)
}

func TestDecideGrantDeckRetire_RejectsDraft(t *testing.T) {
	f := newFixture(t)

	_, err := grantdeck.DecideGrantDeckRetire(f.draftLifecycle(t), grantdeck.GrantDeckRetireCommand{}, changedAt)

	require.ErrorIs(t, err, grantdeck.ErrInvalidStatusTransition)
}

// 公開・使用不可は性能の境界の状態を受け付けない（境界を取り違えた読み方を止める）
func TestDecideGrantDeckStatus_RejectsTheSpecState(t *testing.T) {
	f := newFixture(t)
	registered, _ := f.register(t)

	_, publishErr := grantdeck.DecideGrantDeckPublish(registered, grantdeck.GrantDeckPublishCommand{}, changedAt)
	_, retireErr := grantdeck.DecideGrantDeckRetire(registered, grantdeck.GrantDeckRetireCommand{}, changedAt)

	require.ErrorIs(t, publishErr, grantdeck.ErrInvalidGrantDeckState)
	require.ErrorIs(t, retireErr, grantdeck.ErrInvalidGrantDeckState)
}

// 削除は、性能・ライフサイクルの状態のタグと、名簿の持ち主・今の名前のタグを書く。以後の操作はどちらの境界でも止まる
func TestDecideGrantDeckDelete_DeletesTheDraftAndReleasesItsName(t *testing.T) {
	f := newFixture(t)
	registered, _ := f.register(t)
	lifecycle := f.draftLifecycle(t)
	named := registerName(t, f.id, "火のデッキ")

	events, err := grantdeck.DecideGrantDeckDelete(registered, lifecycle, ownerState(t, f.id, named...), grantdeck.GrantDeckDeleteCommand{DeletedByOperatorID: f.operatorID}, changedAt)

	require.NoError(t, err)
	require.Equal(t, []domain.Event{&grantdeck.GrantDeckDeletedEvent{
		EventMeta: domain.NewEventMeta(changedAt), GrantDeckID: f.id, Name: grantdecktest.Name(t, "火のデッキ"), DeletedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{
		grantdeck.GrantDeckSpecTag(f.id), grantdeck.GrantDeckLifecycleTag(f.id), grantdeck.GrantDeckNameTag(grantdecktest.Name(t, "火のデッキ")), grantdeck.GrantDeckNameOwnerTag(f.id),
	}, events[0].Tags())
	specVersions := domain.Versions{grantdeck.GrantDeckSpecTag(f.id): 2}
	lifecycleVersions := domain.Versions{grantdeck.GrantDeckLifecycleTag(f.id): 2}
	require.Equal(t, grantdeck.DeletedGrantDeck{ID: f.id, Versions: specVersions, Position: 2}, saved(t, registered, events))
	require.Equal(t, grantdeck.DeletedGrantDeck{ID: f.id, Versions: lifecycleVersions, Position: 2}, saved(t, lifecycle, events))
	other := grantdecktest.ID(t, 21)
	_, reuseErr := grantdeck.DecideGrantDeckNameRegister(nameState(t, other, "火のデッキ", append(named, events...)...), grantdeck.GrantDeckNameRegisterCommand{GrantDeckID: other, Name: grantdecktest.Name(t, "火のデッキ")}, changedAt)
	require.NoError(t, reuseErr)
	_, renameErr := grantdeck.DecideGrantDeckNameChange(nameState(t, f.id, "水のデッキ", append(named, events...)...), grantdeck.GrantDeckNameChangeCommand{GrantDeckID: f.id, Name: grantdecktest.Name(t, "水のデッキ")}, changedAt)
	require.ErrorIs(t, renameErr, grantdeck.ErrGrantDeckNotFound)
}

func TestDecideGrantDeckDelete_RejectsNotDraft(t *testing.T) {
	f := newFixture(t)
	named := registerName(t, f.id, "火のデッキ")

	registered, _ := f.register(t)

	_, err := grantdeck.DecideGrantDeckDelete(registered, f.publishedLifecycle(t), ownerState(t, f.id, named...), grantdeck.GrantDeckDeleteCommand{}, changedAt)

	require.ErrorIs(t, err, grantdeck.ErrNotDraft)
}

func (f fixture) deleted(t *testing.T) grantdeck.GrantDeckState {
	t.Helper()
	registered, _ := f.register(t)
	events, err := grantdeck.DecideGrantDeckDelete(registered, f.draftLifecycle(t), ownerState(t, f.id, registerName(t, f.id, "消すデッキ")...), grantdeck.GrantDeckDeleteCommand{}, changedAt)
	require.NoError(t, err)
	return saved(t, registered, events)
}

// 1 回の Load にほかの面・リソースのイベントが並んでも、性能のタグを持つイベントだけを当てる
func TestEvolveGrantDeck_AppliesOnlyEventsWithTheSpecTag(t *testing.T) {
	f := newFixture(t)
	history := f.registerEvents(t)
	history = append(history, &grantdeck.GrantDeckCardCountsChangedEvent{GrantDeckID: f.id, Changes: []grantdeck.GrantDeckCardCountChange{{CardID: cardtest.ID(t, 1), Delta: 2}}})
	history = append(history, &grantdeck.GrantDeckPublishedEvent{GrantDeckID: f.id})
	history = append(history, registerName(t, f.id, "火のデッキ")...)

	state, err := grantdeck.EvolveGrantDeck(grantdeck.GrantDeckSpecInitialState(f.id), recordedEvents(domain.Versions{}, 1, history...))

	require.NoError(t, err)
	versions := domain.Versions{grantdeck.GrantDeckSpecTag(f.id): 2}
	require.Equal(t, grantdeck.GrantDeck{
		ID: f.id, PublicID: publicID, Cards: map[card.ID]card.DeckQuantity{cardtest.ID(t, 1): f.quantity(t, 2)}, Versions: versions, Position: 2,
	}, state)
}

func TestEvolveGrantDeckLifecycle_AppliesOnlyEventsWithTheLifecycleTag(t *testing.T) {
	f := newFixture(t)
	history := f.registerEvents(t)
	history = append(history, &grantdeck.GrantDeckCardCountsChangedEvent{GrantDeckID: f.id, Changes: []grantdeck.GrantDeckCardCountChange{{CardID: cardtest.ID(t, 1), Delta: 2}}})
	history = append(history, &grantdeck.GrantDeckPublishedEvent{GrantDeckID: f.id})
	history = append(history, registerName(t, f.id, "火のデッキ")...)

	state, err := grantdeck.EvolveGrantDeckLifecycle(grantdeck.GrantDeckLifecycleInitialState(f.id), recordedEvents(domain.Versions{}, 1, history...))

	require.NoError(t, err)
	versions := domain.Versions{grantdeck.GrantDeckLifecycleTag(f.id): 2}
	require.Equal(t, grantdeck.GrantDeckLifecycle{ID: f.id, Status: grantdeck.StatusPublished, Versions: versions, Position: 3}, state)
}

func TestGrantDeckNameTag_UsesNormalizedName(t *testing.T) {
	require.Equal(t, grantdeck.GrantDeckNameTag(grantdecktest.Name(t, " abc ")), grantdeck.GrantDeckNameTag(grantdecktest.Name(t, "ＡＢＣ")))
}

func TestDecideGrantDeckNameRegister_RejectsNameInUse(t *testing.T) {
	f := newFixture(t)
	other := grantdecktest.ID(t, 21)
	state := nameState(t, other, "ＡＢＣ", registerName(t, f.id, "abc")...)

	_, err := grantdeck.DecideGrantDeckNameRegister(state, grantdeck.GrantDeckNameRegisterCommand{GrantDeckID: other, Name: grantdecktest.Name(t, "ＡＢＣ")}, changedAt)

	require.ErrorIs(t, err, grantdeck.ErrNameAlreadyRegistered)
}

// 名前を変えると、前の名前は手放され、ほかの配布デッキが使える
func TestDecideGrantDeckNameChange_ReleasesThePreviousName(t *testing.T) {
	f := newFixture(t)
	registered := registerName(t, f.id, "火のデッキ")

	events, err := grantdeck.DecideGrantDeckNameChange(nameState(t, f.id, "炎のデッキ", registered...), grantdeck.GrantDeckNameChangeCommand{GrantDeckID: f.id, Name: grantdecktest.Name(t, "炎のデッキ"), ChangedByOperatorID: f.operatorID}, changedAt)

	require.NoError(t, err)
	require.Equal(t, []domain.Event{&grantdeck.GrantDeckNameChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), PreviousName: grantdecktest.Name(t, "火のデッキ"), Name: grantdecktest.Name(t, "炎のデッキ"), GrantDeckID: f.id, ChangedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{grantdeck.GrantDeckNameTag(grantdecktest.Name(t, "火のデッキ")), grantdeck.GrantDeckNameTag(grantdecktest.Name(t, "炎のデッキ")), grantdeck.GrantDeckNameOwnerTag(f.id)}, events[0].Tags())
	other := grantdecktest.ID(t, 21)
	_, reuseErr := grantdeck.DecideGrantDeckNameRegister(nameState(t, other, "火のデッキ", append(registered, events...)...), grantdeck.GrantDeckNameRegisterCommand{GrantDeckID: other, Name: grantdecktest.Name(t, "火のデッキ")}, changedAt)
	require.NoError(t, reuseErr)
}

func TestDecideGrantDeckNameChange_RejectsNameUsedByAnotherGrantDeck(t *testing.T) {
	f := newFixture(t)
	history := append(registerName(t, f.id, "火のデッキ"), registerName(t, grantdecktest.ID(t, 21), "水のデッキ")...)

	_, err := grantdeck.DecideGrantDeckNameChange(nameState(t, f.id, "水のデッキ", history...), grantdeck.GrantDeckNameChangeCommand{GrantDeckID: f.id, Name: grantdecktest.Name(t, "水のデッキ")}, changedAt)

	require.ErrorIs(t, err, grantdeck.ErrNameAlreadyRegistered)
}

func TestDecideGrantDeckNameChange_IgnoresTheSameName(t *testing.T) {
	f := newFixture(t)

	events, err := grantdeck.DecideGrantDeckNameChange(nameState(t, f.id, "火のデッキ", registerName(t, f.id, "火のデッキ")...), grantdeck.GrantDeckNameChangeCommand{GrantDeckID: f.id, Name: grantdecktest.Name(t, "火のデッキ")}, changedAt)

	require.NoError(t, err)
	require.Empty(t, events)
}

func TestDecideGrantDeckNameChange_RejectsGrantDeckNotInTheRoster(t *testing.T) {
	f := newFixture(t)
	other := grantdecktest.ID(t, 21)

	_, err := grantdeck.DecideGrantDeckNameChange(nameState(t, other, "水のデッキ", registerName(t, f.id, "火のデッキ")...), grantdeck.GrantDeckNameChangeCommand{GrantDeckID: other, Name: grantdecktest.Name(t, "水のデッキ")}, changedAt)

	require.ErrorIs(t, err, grantdeck.ErrGrantDeckNotFound)
}

// 名前のタグを読まなくても、今の名前のタグの版は、その名前を得たイベントから取る（削除で今の名前のタグを書くため）
func TestEvolveGrantDeckNameOwner_TakesTheVersionOfItsCurrentName(t *testing.T) {
	f := newFixture(t)
	other := grantdecktest.ID(t, 21)
	history := append(registerName(t, other, "火のデッキ"), registerName(t, f.id, "水のデッキ")...)
	history = append(history, renameName(t, other, "炎のデッキ", history...)...)
	history = append(history, renameName(t, f.id, "火のデッキ", history...)...)

	state := ownerState(t, f.id, history...)

	require.Equal(t, grantdecktest.Name(t, "火のデッキ"), state.Current)
	require.Equal(t, int64(4), state.Position)
	require.Equal(t, domain.Versions{
		grantdeck.GrantDeckNameOwnerTag(f.id):                      2,
		grantdeck.GrantDeckNameTag(grantdecktest.Name(t, "火のデッキ")): 3,
	}, state.Versions)
}

// 保存した payload から同じイベントに戻る（名前は Go の項目名。項目名を変えると保存済みのイベントが読めなくなる）
func TestGrantDeckEvents_PayloadRoundTrips(t *testing.T) {
	f := newFixture(t)
	registered, registeredEvent := f.register(t)
	events := []domain.Event{registeredEvent}
	_, counted := apply(t, registered, grantdeck.DecideGrantDeckSetCardCounts, grantdeck.GrantDeckSetCardCountsCommand{
		Set: map[card.ID]card.DeckQuantity{cardtest.ID(t, 1): f.quantity(t, 3), cardtest.ID(t, 2): f.quantity(t, 2)}, MatchSpec: f.matchSpec, ChangedByOperatorID: f.operatorID,
	})
	events = append(events, counted...)
	published, publishEvents := apply(t, f.draftLifecycle(t), grantdeck.DecideGrantDeckPublish, grantdeck.GrantDeckPublishCommand{PublishedByOperatorID: f.operatorID})
	events = append(events, publishEvents...)
	_, retireEvents := apply(t, published, grantdeck.DecideGrantDeckRetire, grantdeck.GrantDeckRetireCommand{RetiredByOperatorID: f.operatorID})
	events = append(events, retireEvents...)
	named := registerName(t, f.id, "火のデッキ")
	renamed := renameName(t, f.id, "炎のデッキ", named...)
	deleted, err := grantdeck.DecideGrantDeckDelete(registered, f.draftLifecycle(t), ownerState(t, f.id, append(named, renamed...)...), grantdeck.GrantDeckDeleteCommand{DeletedByOperatorID: f.operatorID}, changedAt)
	require.NoError(t, err)
	events = append(append(append(events, named...), renamed...), deleted...)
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
