// 判断の境界を読んで判断し、保存する流れ。画面の revision と比べるかで口を分ける（比べる ExecuteSince・比べない Execute）。
// 境界はドメインのパッケージがコマンドごとに domain.Boundary で持つ。前の形のリソース（境界の読み方をこのパッケージの
// リソースの名前のファイルに書いたもの）は、移すまで Change を使う（core#228）
package boundary

import (
	"context"
	"errors"
	"math/rand/v2"
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 画面が見ていた時点より後に、ほかの操作で対象が変わっていた（読んでから保存するまでの間を含む）
var ErrRevisionConflict = errors.New("boundary: revision conflict")

// 判断の境界 1 つ分の読み方。作るのはこのパッケージのリソースごとの関数だけ
type Boundary[S domain.State] struct {
	tags []domain.Tag
	// 読んだイベントから State を作る。対象が無ければ、そのリソースのドメインの「見つからない」エラーを返す
	evolve func(events []domain.RecordedEvent) (S, error)
	// 対象の最後のイベントの位置。名簿の名前のタグのようにほかの対象のイベントも読む境界では、対象の分だけを返す
	position func(state S) int64
}

// Save の衝突でやり直す回数の上限。衝突は同じ対象・同じ値（名前等）の操作が重なったときだけなので、ふつうは 1 回で済む
const conflictAttempts = 10

// やり直す前に待つ時間の上限の単位。回を追うごとに広げ、待つ時間をばらす（同時に衝突した操作が、また同時に読み直して衝突し続けないため）
const conflictBackoff = 5 * time.Millisecond

// Save の衝突（domain.ErrConflict）のときだけ、待ってから attempt をやり直す。上限まで衝突し続ければ domain.ErrConflict を返す
func RetryOnConflict[T any](ctx context.Context, attempt func() (T, error)) (T, error) {
	for i := range conflictAttempts - 1 {
		result, err := attempt()
		if !errors.Is(err, domain.ErrConflict) {
			return result, err
		}
		wait := rand.N(conflictBackoff * time.Duration(i+1))
		select {
		case <-ctx.Done():
			var zero T
			return zero, ctx.Err()
		case <-time.After(wait):
		}
	}
	return attempt()
}

// 画面が見た時点（seen。read model の revision）より後に対象が変わっていれば ErrRevisionConflict。
// 一致ではなく「より後か」で比べるのは、比べる範囲をこのコマンドが読む境界だけにするため
// （画面は別の境界のイベントも当てた時点を送ってくるので、一致を求めると、画面に映すものが増えるほど断る範囲が広がる）。
// Save が衝突したら読み直して比べからやり直す（間に対象が変わっていれば比べで断るので、見ていない変更の上に書かない）。
// 返すのは新しい revision（保存した最後のイベントの位置。変わらない操作なら seen のまま）
func Change[S domain.State](ctx context.Context, store domain.EventStore, b Boundary[S], seen int64, decide func(state S) ([]domain.Event, error)) (int64, error) {
	revision, err := RetryOnConflict(ctx, func() (int64, error) {
		return changeOnce(ctx, store, b, seen, decide)
	})
	// 上限まで衝突し続けたのは、ほかの操作に追い越され続けたということなので、先に変えられたのと同じに扱う
	if errors.Is(err, domain.ErrConflict) {
		return 0, ErrRevisionConflict
	}
	return revision, err
}

// 画面が見た時点（seen。read model の revision）から対象が変わっていなければ実行する。比べ方と衝突の扱いは Change と同じで、
// 境界が domain.Boundary の形のリソースが使う（core#228。前の形のリソースは移すまで Change を使う）。
// 1 回分の流れ（読む → 比べる → Evolve → Decide → 保存）は、ここに上から順に書く（ExecuteOnce と共通の関数に切り出すと、
// 比べるところで別の関数に飛び、1 回の流れが 1 か所で読めなかったため。2026-12-14 オーナー）。
// 返すのは新しい revision（保存した最後のイベントの位置。変わらない操作なら seen のまま）
func ExecuteSince[S any](
	ctx context.Context, store domain.EventStore, b domain.Boundary[S], seen int64,
	decide func(state S) ([]domain.Event, error),
) (int64, error) {
	revision, err := RetryOnConflict(ctx, func() (int64, error) {
		loaded, err := store.Load(ctx, b.Tags()...)
		if err != nil {
			return 0, err
		}
		if b.Position(loaded) > seen {
			return 0, ErrRevisionConflict
		}
		state, err := b.Evolve(loaded)
		if err != nil {
			return 0, err
		}
		events, err := decide(state)
		if err != nil {
			return 0, err
		}
		if len(events) == 0 {
			return seen, nil
		}
		saved, err := store.Save(ctx, b.Condition(loaded), events)
		if err != nil {
			return 0, err
		}
		return saved[len(saved)-1].Position, nil
	})
	// 上限まで衝突し続けたのは、ほかの操作に追い越され続けたということなので、先に変えられたのと同じに扱う
	if errors.Is(err, domain.ErrConflict) {
		return 0, ErrRevisionConflict
	}
	return revision, err
}

// 画面の revision と比べずに実行する（ログインでの紐づけ等、画面を通らない操作）。ExecuteOnce を、保存の衝突でやり直すだけ。
// 上限まで衝突し続ければ domain.ErrConflict を返す（比べる revision が無いので「先に変えられた」にはしない）。
// decide は読み直すたびに呼ばれるので、判断の結果を外に渡すときは、最後に呼ばれたときの値を使う
func Execute[S any](
	ctx context.Context, store domain.EventStore, b domain.Boundary[S],
	decide func(state S) ([]domain.Event, error),
) error {
	_, err := RetryOnConflict(ctx, func() ([]domain.RecordedEvent, error) {
		return ExecuteOnce(ctx, store, b, decide)
	})
	return err
}

// 境界を 1 回読み、判断して保存する（やり直さない）。ID の発行と同じ取引で読んで保存する登録のように、
// やり直しを取引の外で囲む操作が直接使う。decide がイベントを返さなければ保存しない。
// 返すのは保存したイベント（保存しなければ空。登録の結果と revision を作るため）
func ExecuteOnce[S any](
	ctx context.Context, store domain.EventStore, b domain.Boundary[S],
	decide func(state S) ([]domain.Event, error),
) ([]domain.RecordedEvent, error) {
	loaded, err := store.Load(ctx, b.Tags()...)
	if err != nil {
		return nil, err
	}
	state, err := b.Evolve(loaded)
	if err != nil {
		return nil, err
	}
	events, err := decide(state)
	if err != nil || len(events) == 0 {
		return nil, err
	}
	return store.Save(ctx, b.Condition(loaded), events)
}

func changeOnce[S domain.State](ctx context.Context, store domain.EventStore, b Boundary[S], seen int64, decide func(state S) ([]domain.Event, error)) (int64, error) {
	loaded, err := store.Load(ctx, b.tags...)
	if err != nil {
		return 0, err
	}
	state, err := b.evolve(loaded)
	if err != nil {
		return 0, err
	}
	if b.position(state) > seen {
		return 0, ErrRevisionConflict
	}
	events, err := decide(state)
	if err != nil {
		return 0, err
	}
	if len(events) == 0 {
		return seen, nil
	}
	saved, err := store.Save(ctx, domain.SaveCondition{Write: state.GetVersions()}, events)
	if err != nil {
		return 0, err
	}
	return saved[len(saved)-1].Position, nil
}
