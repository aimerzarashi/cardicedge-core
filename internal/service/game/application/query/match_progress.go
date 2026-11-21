package query

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/match"
)

// 対戦の進み。画面は手元の版と比べ、進んでいれば差分を query で読む
type MatchProgress struct {
	ID       uuid.UUID
	Revision int64
	// その版のイベントの起きた時刻
	OccurredAt time.Time
}

// 対戦の最新のイベント。RewardsCompleted は、それが全員の戦利品の受け取りが済んだ（対戦の流れの終わり）か
type MatchHead struct {
	Revision         int64
	OccurredAt       time.Time
	RewardsCompleted bool
}

// DB から対戦の最新のイベントを読み直す
type LoadMatchHeadFunc func(ctx context.Context, id match.ID) (MatchHead, error)

// つないでいる購読者に対戦の進みを配る。送る値は間隔ごとに DB から読み直し、変わらなくても送る。
// イベントの通知を受けて読み直さないのは、通知のために DB の LISTEN/NOTIFY に頼らないため（core#198。画面に届くのは最大で間隔の分だけ遅れる）。
// 購読者が遅くても、送るのは送るときに読んだ最新の版だけで、間の版はまとまる（版ごとに溜めると、遅い購読者の分が増え続けるため）
type MatchProgressBroker struct {
	authorize AuthorizeMatchFunc
	loadHead  LoadMatchHeadFunc
	interval  time.Duration

	mu          sync.Mutex
	closed      bool
	subscribers map[*matchProgressSubscriber]struct{}
}

// interval は、読み直して送る間隔（正の値）。何も流れない時間で切る中継に切られないよう、それより十分短くする
func NewMatchProgressBroker(authorize AuthorizeMatchFunc, loadHead LoadMatchHeadFunc, interval time.Duration) *MatchProgressBroker {
	return &MatchProgressBroker{
		authorize: authorize, loadHead: loadHead, interval: interval,
		subscribers: make(map[*matchProgressSubscriber]struct{}),
	}
}

type matchProgressSubscriber struct {
	// 配り役を閉じた
	closed chan struct{}
}

// 参加していない・無い対戦は ErrMatchNotFound。返したチャネルへ、つないだ直後に今の版を、その後は interval ごとに読み直した最新の版を送る。
// 全員が戦利品を受け取り終えたら、その版を送ってから閉じる。ctx が終わるか配り役を閉じても閉じる。
// 受け手は、チャネルが閉じるまで読み続けること（読まなくなると送る側が待つので、ctx を取り消して止める）
func (b *MatchProgressBroker) Subscribe(ctx context.Context, playerID uuid.UUID, matchID uuid.UUID) (<-chan MatchProgress, error) {
	id, err := b.authorize(ctx, playerID, matchID)
	if err != nil {
		return nil, err
	}
	subscriber := &matchProgressSubscriber{closed: make(chan struct{})}
	if !b.add(subscriber) {
		closed := make(chan MatchProgress)
		close(closed)
		return closed, nil
	}
	head, err := b.loadHead(ctx, id)
	if err != nil {
		b.remove(subscriber)
		return nil, err
	}
	out := make(chan MatchProgress)
	go b.serve(ctx, id, matchID, subscriber, head, out)
	return out, nil
}

func (b *MatchProgressBroker) serve(ctx context.Context, id match.ID, matchID uuid.UUID, subscriber *matchProgressSubscriber, head MatchHead, out chan<- MatchProgress) {
	defer close(out)
	defer b.remove(subscriber)
	ticker := time.NewTicker(b.interval)
	defer ticker.Stop()
	for {
		// 受け手が受け取るまでの間も間隔ごとに読み直し、送る値を最新に取り替える（古い版を送らない）
	sending:
		for {
			select {
			case out <- MatchProgress{ID: matchID, Revision: head.Revision, OccurredAt: head.OccurredAt}:
				break sending
			case <-ticker.C:
				head = b.reload(ctx, id, head)
			case <-ctx.Done():
				return
			case <-subscriber.closed:
				return
			}
		}
		if head.RewardsCompleted {
			return
		}
		select {
		case <-ticker.C:
			head = b.reload(ctx, id, head)
		case <-ctx.Done():
			return
		case <-subscriber.closed:
			return
		}
	}
}

// 読めなければ前の値のまま送り、次の間隔でやり直す（つないだ後の一時的な DB の失敗で購読を落とさない）
func (b *MatchProgressBroker) reload(ctx context.Context, id match.ID, head MatchHead) MatchHead {
	latest, err := b.loadHead(ctx, id)
	if err != nil {
		slog.WarnContext(ctx, "failed to reload match progress", "error", err)
		return head
	}
	return latest
}

// すべての購読を閉じる。止めるとき、つなぎっぱなしの接続でシャットダウンの時間を使い切らないために先に呼ぶ。
// 閉じた後に来た購読は、何も送らずに閉じる
func (b *MatchProgressBroker) Close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return
	}
	b.closed = true
	for subscriber := range b.subscribers {
		close(subscriber.closed)
	}
}

func (b *MatchProgressBroker) add(subscriber *matchProgressSubscriber) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return false
	}
	b.subscribers[subscriber] = struct{}{}
	return true
}

func (b *MatchProgressBroker) remove(subscriber *matchProgressSubscriber) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.subscribers, subscriber)
}
