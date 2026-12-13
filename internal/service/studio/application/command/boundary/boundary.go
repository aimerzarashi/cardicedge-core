// 判断の境界の読み方（タグ・Evolve・対象の位置）と、それを読んで比べて保存する流れ。
// 境界の読み方はリソースごとに 1 回だけ（このパッケージのリソースの名前のファイルに）書き、変える操作はどれも Change を通す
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

// 画面の revision と比べない操作（ログインでの紐づけ等）の流れ。境界を 1 回で読み、判断して保存する。
// 保存が衝突したら読み直して判断し直し、上限まで衝突し続ければ domain.ErrConflict を返す
// （比べる revision が無いので「先に変えられた」にはしない）。decide がイベントを返さなければ保存しない。
// decide は読み直すたびに呼ばれるので、判断の結果を外に渡すときは、最後に呼ばれたときの値を使う
func Run[S any](ctx context.Context, store domain.EventStore, b domain.Boundary[S], decide func(state S) ([]domain.Event, error)) error {
	_, err := RetryOnConflict(ctx, func() (struct{}, error) {
		return struct{}{}, RunOnce(ctx, store, b, decide)
	})
	return err
}

// Run の 1 回分（やり直さない）。ID の発行と同じ取引で読んで保存する登録のように、やり直しを取引の外で囲む操作が使う
func RunOnce[S any](ctx context.Context, store domain.EventStore, b domain.Boundary[S], decide func(state S) ([]domain.Event, error)) error {
	loaded, err := store.Load(ctx, b.Tags()...)
	if err != nil {
		return err
	}
	state, err := b.Evolve(loaded)
	if err != nil {
		return err
	}
	events, err := decide(state)
	if err != nil {
		return err
	}
	if len(events) == 0 {
		return nil
	}
	if _, err := store.Save(ctx, b.Condition(loaded), events); err != nil {
		return err
	}
	return nil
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
