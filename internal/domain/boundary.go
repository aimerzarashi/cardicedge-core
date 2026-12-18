package domain

import (
	"context"
	"errors"
	"math/rand/v2"
	"time"
)

// 保存の条件。Write は書くタグの読んだ版で、書くイベントのタグの版はここから 1 つずつ振る。
// Read は判断の前提として読んだだけのタグの版で、版を進めず、保存のときに進んでいないことだけを確かめる
type SaveCondition struct {
	Write Versions
	Read  Versions
}

// 判断の境界 1 つ分。コマンド 1 つにつき 1 つ作り、State・Evolve・Decide と同じドメインのパッケージに置く。
// 版と位置は State に持たせず、境界が読んだイベントのタグから集める
type Boundary[S any] struct {
	writeTags []Tag
	readTags  []Tag
	evolve    func(events []RecordedEvent) (S, error)
	position  func(events []RecordedEvent) int64
}

// writeTags は書くタグ（判断の結果のイベントに付き、画面の revision と比べる）、readTags は読むだけのタグ。
// 同じタグを両方に入れない（読むだけのタグには書けず、保存が ErrUnreadTag を返す）
func NewBoundary[S any](writeTags, readTags []Tag, evolve func(events []RecordedEvent) (S, error)) Boundary[S] {
	return Boundary[S]{writeTags: writeTags, readTags: readTags, evolve: evolve}
}

// 画面の revision と比べる位置を、書くタグの最後のイベントから変える。
// 名前の名簿のように、書くタグにほかの対象のイベントも並ぶ境界が、対象の分だけを返すために使う
func (b Boundary[S]) WithPosition(position func(events []RecordedEvent) int64) Boundary[S] {
	b.position = position
	return b
}

// 1 回で読むタグ（書くタグ → 読むタグ）
func (b Boundary[S]) Tags() []Tag {
	tags := make([]Tag, 0, len(b.writeTags)+len(b.readTags))
	tags = append(tags, b.writeTags...)
	return append(tags, b.readTags...)
}

func (b Boundary[S]) Evolve(events []RecordedEvent) (S, error) {
	return b.evolve(events)
}

// 画面の revision と比べる位置。既定は書くタグのどれかを持つ最後のイベントの位置（読むタグは比べない。
// 読むだけのものの変更で、画面が見ていない操作を「先に変えられた」にしないため）
func (b Boundary[S]) Position(events []RecordedEvent) int64 {
	if b.position != nil {
		return b.position(events)
	}
	return LastPositionOf(b.writeTags, events)
}

// 読んだイベントから保存の条件を作る
func (b Boundary[S]) Condition(events []RecordedEvent) SaveCondition {
	return SaveCondition{
		Write: WriteVersions(b.writeTags, b.readTags, events),
		Read:  ReadVersions(b.readTags, events),
	}
}

// 書くための版。書くタグ（イベントが無ければ 0）に加えて、読んだイベントに付いたほかのタグの版も集める。
// 名前を変えるときの前の名前のように、読む前に値が分からないタグの版も、前の名前を取ったイベントのタグから拾えるため。
// 読んだイベントで見えた版が古ければ、保存が衝突して読み直すので安全側に倒れる。
// 読むだけのタグは入れない（書けば ErrUnreadTag にして、読むだけのはずのタグへの書き込みを見つけるため）
func WriteVersions(writeTags, readTags []Tag, events []RecordedEvent) Versions {
	read := make(map[Tag]bool, len(readTags))
	for _, tag := range readTags {
		read[tag] = true
	}
	versions := NewVersions(writeTags...)
	for _, recorded := range events {
		for _, tag := range recorded.Tags {
			if read[tag.Tag] {
				continue
			}
			if tag.Version > versions[tag.Tag] {
				versions[tag.Tag] = tag.Version
			}
		}
	}
	return versions
}

// 読むだけのタグの、読んだ最後の版（イベントが無ければ 0）
func ReadVersions(readTags []Tag, events []RecordedEvent) Versions {
	versions := NewVersions(readTags...)
	for _, recorded := range events {
		for _, tag := range recorded.Tags {
			if current, ok := versions[tag.Tag]; ok && tag.Version > current {
				versions[tag.Tag] = tag.Version
			}
		}
	}
	return versions
}

// 渡したタグのどれかを持つ最後のイベントの位置（無ければ 0）
func LastPositionOf(tags []Tag, events []RecordedEvent) int64 {
	wanted := make(map[Tag]bool, len(tags))
	for _, tag := range tags {
		wanted[tag] = true
	}
	var position int64
	for _, recorded := range events {
		for _, tag := range recorded.Tags {
			if wanted[tag.Tag] {
				position = recorded.Position
				break
			}
		}
	}
	return position
}

// ここから下は、境界を読んで判断し、保存する流れ。画面の revision と比べるかで口を分ける（比べる ExecuteSince・比べない Execute）。
// studio と game のコマンドが共通に使う（サービスごとに縦に切る決まり（core#34）の例外。流れは境界の型と対で、
// サービスごとに違う扱いが無いため。2026-12-14 オーナー。core#228）

// Save の衝突でやり直す回数の上限。衝突は同じ対象・同じ値（名前等）の操作が重なったときだけなので、ふつうは 1 回で済む
const conflictAttempts = 10

// やり直す前に待つ時間の上限の単位。回を追うごとに広げ、待つ時間をばらす（同時に衝突した操作が、また同時に読み直して衝突し続けないため）
const conflictBackoff = 5 * time.Millisecond

// Save の衝突（ErrConflict）のときだけ、待ってから attempt をやり直す。上限まで衝突し続ければ ErrConflict を返す
func RetryOnConflict[T any](ctx context.Context, attempt func() (T, error)) (T, error) {
	for i := range conflictAttempts - 1 {
		result, err := attempt()
		if !errors.Is(err, ErrConflict) {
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

// 画面が見た時点（seen。read model の revision）から対象が変わっていなければ実行する。変わっていれば ErrRevisionConflict。
// 一致ではなく「より後か」で比べるのは、比べる範囲をこのコマンドの書くタグだけにするため
// （画面は別の境界のイベントも当てた時点を送ってくるので、一致を求めると、画面に映すものが増えるほど断る範囲が広がる）。
// Save が衝突したら読み直して比べからやり直す（間に対象が変わっていれば比べで断るので、見ていない変更の上に書かない）。
// 1 回分の流れ（読む → 比べる → Evolve → Decide → 保存）は、ここに上から順に書く（ExecuteOnce と共通の関数に切り出すと、
// 比べるところで別の関数に飛び、1 回の流れが 1 か所で読めなかったため。2026-12-14 オーナー）。
// 返すのは新しい revision（保存した最後のイベントの位置。変わらない操作なら seen のまま）
func ExecuteBoundarySince[S any](
	ctx context.Context, store EventStore, b Boundary[S], seen int64,
	decide func(state S) ([]Event, error),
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
	if errors.Is(err, ErrConflict) {
		return 0, ErrRevisionConflict
	}
	return revision, err
}

// 画面の revision と比べずに実行する（ログインでの紐づけ等、画面を通らない操作）。ExecuteOnce を、保存の衝突でやり直すだけ。
// 上限まで衝突し続ければ ErrConflict を返す（比べる revision が無いので「先に変えられた」にはしない）。
// decide は読み直すたびに呼ばれるので、判断の結果を外に渡すときは、最後に呼ばれたときの値を使う
func ExecuteBoundary[S any](
	ctx context.Context, store EventStore, b Boundary[S],
	decide func(state S) ([]Event, error),
) error {
	_, err := RetryOnConflict(ctx, func() ([]RecordedEvent, error) {
		return ExecuteBoundaryOnce(ctx, store, b, decide)
	})
	return err
}

// 境界を 1 回読み、判断して保存する（やり直さない）。ID の発行と同じ取引で読んで保存する登録のように、
// やり直しを取引の外で囲む操作が直接使う。decide がイベントを返さなければ保存しない。
// 返すのは保存したイベント（保存しなければ空。登録の結果と revision を作るため）
func ExecuteBoundaryOnce[S any](
	ctx context.Context, store EventStore, b Boundary[S],
	decide func(state S) ([]Event, error),
) ([]RecordedEvent, error) {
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
