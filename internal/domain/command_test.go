package domain_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

var (
	ownerTag  = domain.NewTag(domain.NewTagType("test.owner"), domain.NewTagValue("1"))
	oldName   = domain.NewTag(domain.NewTagType("test.name"), domain.NewTagValue("old"))
	newName   = domain.NewTag(domain.NewTagType("test.name"), domain.NewTagValue("new"))
	targetTag = domain.NewTag(domain.NewTagType("test.target"), domain.NewTagValue("9"))
)

func recorded(position int64, tags ...domain.RecordedTag) domain.RecordedEvent {
	return domain.RecordedEvent{Position: position, Tags: tags}
}

func at(tag domain.Tag, version int64) domain.RecordedTag {
	return domain.RecordedTag{Tag: tag, Version: version}
}

type testEvent struct {
	domain.EventMeta
	tags []domain.Tag
}

func (e *testEvent) WriteTags() []domain.Tag {
	return e.tags
}

func (*testEvent) EventType() domain.EventName {
	return domain.NewEventName("TestEvent")
}

func (*testEvent) SchemaVersion() int {
	return 1
}

// 判断はせず、読んだイベントの数を State にし、決めたイベントを出すだけのコマンド
type testCommand struct {
	revisionTags  []domain.Tag
	referenceTags []domain.Tag
	events        []domain.Event
	err           error
}

func (c testCommand) RevisionTags() []domain.Tag {
	return c.revisionTags
}

func (c testCommand) ReferenceTags() []domain.Tag {
	return c.referenceTags
}

func (c testCommand) Evolve(events []domain.RecordedEvent) (int, error) {
	return len(events), nil
}

func (c testCommand) Decide(int, time.Time) ([]domain.Event, error) {
	return c.events, c.err
}

// 読むタグで選んだイベントを返し、保存の条件を覚えるだけのストア
type testStore struct {
	events    []domain.RecordedEvent
	condition domain.SaveCondition
}

func (s *testStore) Load(_ context.Context, tags ...domain.Tag) ([]domain.RecordedEvent, error) {
	var loaded []domain.RecordedEvent
	for _, event := range s.events {
		for _, tag := range tags {
			if event.HasTag(tag) {
				loaded = append(loaded, event)
				break
			}
		}
	}
	return loaded, nil
}

func (s *testStore) Save(
	_ context.Context, condition domain.SaveCondition, events []domain.Event,
) ([]domain.RecordedEvent, error) {
	s.condition = condition
	return []domain.RecordedEvent{{Position: 100}}, nil
}

func (s *testStore) HasTagType(context.Context, domain.TagType) (bool, error) {
	return false, nil
}

func TestNewSaveCondition_WritableVersionsIncludeTagsOfLoadedEvents(t *testing.T) {
	loaded := []domain.RecordedEvent{recorded(10, at(ownerTag, 1), at(oldName, 1))}
	events := []domain.Event{&testEvent{tags: []domain.Tag{ownerTag, oldName, newName}}}

	condition := domain.NewSaveCondition([]domain.Tag{ownerTag, newName}, loaded, events)

	require.Equal(t, domain.Versions{ownerTag: 1, newName: 0, oldName: 1}, condition.Write)
	require.Equal(t, domain.Versions{}, condition.Read)
}

func TestNewSaveCondition_ReadHasOnlyReadTagsNotWritten(t *testing.T) {
	loaded := []domain.RecordedEvent{recorded(10, at(ownerTag, 1)), recorded(12, at(targetTag, 3), at(oldName, 2))}
	events := []domain.Event{&testEvent{tags: []domain.Tag{ownerTag}}}

	condition := domain.NewSaveCondition([]domain.Tag{ownerTag, targetTag}, loaded, events)

	require.Equal(t, domain.Versions{targetTag: 3}, condition.Read)
}

func TestExecuteSince_ComparesTheRevisionWithRevisionTagsOnly(t *testing.T) {
	store := &testStore{events: []domain.RecordedEvent{recorded(10, at(ownerTag, 1)), recorded(20, at(newName, 1))}}
	command := testCommand{
		revisionTags:  []domain.Tag{ownerTag},
		referenceTags: []domain.Tag{newName},
		events:        []domain.Event{&testEvent{tags: []domain.Tag{ownerTag}}},
	}

	revision, err := domain.ExecuteSince(t.Context(), store, command, 10, time.Unix(0, 0))

	require.NoError(t, err)
	require.Equal(t, int64(100), revision)
	require.Equal(t, domain.Versions{newName: 1}, store.condition.Read)
}

func TestExecuteSince_RejectsWhenRevisionTagsMovedAfterTheRevision(t *testing.T) {
	store := &testStore{events: []domain.RecordedEvent{recorded(10, at(ownerTag, 1)), recorded(20, at(ownerTag, 2))}}
	command := testCommand{revisionTags: []domain.Tag{ownerTag}}

	_, err := domain.ExecuteSince(t.Context(), store, command, 10, time.Unix(0, 0))

	require.ErrorIs(t, err, domain.ErrRevisionConflict)
}

// 削除済み等の今の状態から決まる誤りは、revision が古くても「先に変えられた」で隠さない
func TestExecuteSince_ReturnsTheDecideErrorBeforeTheRevisionConflict(t *testing.T) {
	store := &testStore{events: []domain.RecordedEvent{recorded(10, at(ownerTag, 1)), recorded(20, at(ownerTag, 2))}}
	deleted := errors.New("deleted")
	command := testCommand{revisionTags: []domain.Tag{ownerTag}, err: deleted}

	_, err := domain.ExecuteSince(t.Context(), store, command, 10, time.Unix(0, 0))

	require.ErrorIs(t, err, deleted)
}

func TestLastPositionOf_IsTheLastEventWithAnyOfTheTags(t *testing.T) {
	events := []domain.RecordedEvent{
		recorded(10, at(ownerTag, 1)),
		recorded(12, at(targetTag, 1)),
		recorded(15, at(newName, 4)),
	}

	require.Equal(t, int64(12), domain.LastPositionOf([]domain.Tag{ownerTag, targetTag}, events))
}
