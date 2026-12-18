package eventdriven

import (
	"maps"
	"slices"
	"sync"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/eventstore"
)

// 1 つの処理の単位（購読者 × 単位の鍵）。購読者の宣言 Subscriber と紛れないよう work と呼ぶ
type workKey struct {
	subscriberID int16
	unit         Unit
}

type keyState struct {
	running bool
	// まだ渡していないイベント（id → イベント）。同じイベントを何回積まれても 1 つにまとめる
	events map[int64]eventstore.StoredEvent
}

// 処理を待つ単位の列。同じ単位は 1 本のワーカーだけが処理する（単位の中の順を保つため）。
// 処理中に積まれたイベントは、終わった後にもう 1 回渡す。列に上限を設けないのは、単位ごとにまとめるため、
// 列の長さが待っている単位の数を超えないから
type scheduler struct {
	mu     sync.Mutex
	cond   *sync.Cond
	states map[workKey]*keyState
	ready  []workKey
	closed bool
}

func newScheduler() *scheduler {
	s := &scheduler{states: make(map[workKey]*keyState)}
	s.cond = sync.NewCond(&s.mu)
	return s
}

// 1 回の受け箱の読み込みで積むものを、1 回のロックでまとめて積む。待たずに返す（受け箱を読む Poller を止めないため）。
// 1 つずつ積むと、同じ取引で入った単位のイベントのうち後のものだけを積んだところで、ワーカーが単位を取り出して先に当てるため
// （core#219 で、オペレーターの登録より先に、同じ取引で保存したアドレスの登録のイベントを当てていた）
func (s *scheduler) enqueue(pendings []pendingEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, pending := range pendings {
		state, ok := s.states[pending.key]
		if !ok {
			state = &keyState{events: make(map[int64]eventstore.StoredEvent)}
			s.states[pending.key] = state
			s.push(pending.key)
		}
		state.events[pending.event.ID] = pending.event
	}
}

// 処理する単位と、その単位で待っているイベント（id の順）を待って返す。close の後は false を返す
func (s *scheduler) next() (workKey, []eventstore.StoredEvent, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for len(s.ready) == 0 && !s.closed {
		s.cond.Wait()
	}
	if s.closed {
		return workKey{}, nil, false
	}
	key := s.ready[0]
	s.ready = s.ready[1:]
	state := s.states[key]
	state.running = true
	events := slices.SortedFunc(maps.Values(state.events), func(a, b eventstore.StoredEvent) int {
		return int(a.ID - b.ID)
	})
	clear(state.events)
	return key, events, true
}

// next で受け取った単位の処理を終えたら、成否によらず必ず呼ぶ。処理中に積まれたイベントがあれば、もう 1 回渡す
func (s *scheduler) done(key workKey) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state := s.states[key]
	if len(state.events) == 0 {
		delete(s.states, key)
		return
	}
	state.running = false
	s.push(key)
}

// next で受け取った単位を、処理せずに手放す（ほかの台が処理中で、ロックが取れなかったとき）。処理中に積まれたイベントも捨てる。
// どのイベントも受け箱に残るので、ロックを持つ台が処理するか、Poller が拾い直す
func (s *scheduler) skip(key workKey) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.states, key)
}

func (s *scheduler) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	s.cond.Broadcast()
}

// mu を持って呼ぶ
func (s *scheduler) push(key workKey) {
	s.ready = append(s.ready, key)
	s.cond.Signal()
}
