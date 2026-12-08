package eventdriven

import (
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/eventstore"
)

func eventIDs(events []eventstore.StoredEvent) []int64 {
	ids := make([]int64, len(events))
	for i, event := range events {
		ids[i] = event.ID
	}
	return ids
}

func pending(key workKey, id int64) pendingEvent {
	event := eventstore.StoredEvent{ID: id}
	return pendingEvent{key: key, event: event}
}

// 1 回の読み込みで積んだ単位のイベントは、後のものだけ先に渡さない（同じ取引で入った登録とアドレスの登録の順を保つ）
func TestScheduler_HandsOverEventsOfUnitInIDOrderOnce(t *testing.T) {
	s := newScheduler()
	key := workKey{subscriberID: 1, unit: NewUnit("a")}
	s.enqueue([]pendingEvent{pending(key, 3), pending(key, 1), pending(key, 2), pending(key, 1)})

	got, events, ok := s.next()

	require.True(t, ok)
	require.Equal(t, key, got)
	require.Equal(t, []int64{1, 2, 3}, eventIDs(events))
}

func TestScheduler_HandsOverAgainEventsAddedWhileRunning(t *testing.T) {
	s := newScheduler()
	key := workKey{subscriberID: 1, unit: NewUnit("a")}
	other := workKey{subscriberID: 1, unit: NewUnit("b")}
	s.enqueue([]pendingEvent{pending(key, 1)})
	_, _, _ = s.next()

	// 処理中の単位は、ほかのワーカーに渡さない
	s.enqueue([]pendingEvent{pending(key, 2)})
	s.enqueue([]pendingEvent{pending(other, 3)})
	got, _, _ := s.next()
	require.Equal(t, other, got)

	s.done(key)
	got, events, ok := s.next()

	require.True(t, ok)
	require.Equal(t, key, got)
	require.Equal(t, []int64{2}, eventIDs(events))
}

func TestScheduler_SkipDropsEventsOfUnit(t *testing.T) {
	s := newScheduler()
	key := workKey{subscriberID: 1, unit: NewUnit("a")}
	s.enqueue([]pendingEvent{pending(key, 1)})
	_, _, _ = s.next()
	s.enqueue([]pendingEvent{pending(key, 2)})

	s.skip(key)
	s.enqueue([]pendingEvent{pending(key, 3)})
	_, events, _ := s.next()

	require.Equal(t, []int64{3}, eventIDs(events))
}

func TestScheduler_NextReturnsFalseAfterClose(t *testing.T) {
	s := newScheduler()
	s.close()

	_, _, ok := s.next()

	require.False(t, ok)
}
