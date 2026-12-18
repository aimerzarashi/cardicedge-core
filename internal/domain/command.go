package domain

import (
	"context"
	"errors"
	"time"
)

// 判断 1 つ分。読むタグ・Evolve・Decide をコマンドが持ち、流れはコマンドを 1 つ受け取る（境界の関数と Decide の関数を分け、
// 無名関数でつないでいた形から変えた。2026-12-18 オーナー。core#229）。書くタグはコマンドに言わせず、Decide が出したイベントの
// WriteTags で決まる。RevisionTags と ReferenceTags を合わせたものを読み、同じタグを両方に並べない
type Command[S any] interface {
	// 読んで、画面の revision と比べる、自分の entity のタグ（ライフサイクル・性能・名前の持ち主）
	RevisionTags() []Tag
	// 読むが revision とは比べないタグ。ほかの entity のイベントも載るもの（新しい名前・入れるカードのライフサイクル）で、
	// 比べると画面の revision を超えて正しい操作が断られ続けるため
	ReferenceTags() []Tag
	Evolve(events []RecordedEvent) (S, error)
	Decide(state S, now time.Time) ([]Event, error)
}

func readTagsOf[S any](command Command[S]) []Tag {
	revisionTags := command.RevisionTags()
	referenceTags := command.ReferenceTags()
	tags := make([]Tag, 0, len(revisionTags)+len(referenceTags))
	tags = append(tags, revisionTags...)
	return append(tags, referenceTags...)
}

// 保存の条件を、読んだタグと出すイベントから作る。Write は書いてよいタグの版で、読むタグ（イベントが無ければ 0）と、
// 読んだイベントに付いていたほかのタグ（読む前に値が分からない、手放す前の名前等）。保存は書くタグをこの中からだけ探し、
// 無ければ ErrUnreadTag にする。Read は書かない読むタグの版で、進んでいないことだけを確かめる
// （書く読むタグを Read に入れると、自分の書き込みで進んだ版を衝突と見るため）
func NewSaveCondition(readTags []Tag, loaded []RecordedEvent, events []Event) SaveCondition {
	write := NewVersions(readTags...)
	for _, recorded := range loaded {
		for _, tag := range recorded.Tags {
			write[tag.Tag] = max(write[tag.Tag], tag.Version)
		}
	}
	written := make(map[Tag]bool)
	for _, event := range events {
		for _, tag := range event.WriteTags() {
			written[tag] = true
		}
	}
	read := Versions{}
	for _, tag := range readTags {
		if !written[tag] {
			read[tag] = write[tag]
		}
	}
	return SaveCondition{Write: write, Read: read}
}

// 画面が見た時点（seen。read model の revision）より後に、revision のタグが付いたイベントがあれば ErrRevisionConflict。
// 1 回分の流れ（読む → Evolve → Decide → 比べる → 保存）は、ここに上から順に書く（ExecuteBoundarySince と同じ理由。2026-12-14 オーナー）。
// Decide の誤りを比べより先に返すのは、削除済み等の今の状態から決まる事実を「先に変えられた」で隠さないため（削除はライフサイクルの
// タグを書くので、画面が持つ削除の前の revision と比べると必ず古くなり、削除済みが画面に届かない。2026-12-18 オーナー。core#229）。
// 返すのは新しい revision（保存した最後のイベントの位置。変わらない操作なら seen のまま）
func ExecuteSince[S any](
	ctx context.Context, store EventStore, command Command[S], seen int64, now time.Time,
) (int64, error) {
	readTags := readTagsOf(command)
	revision, err := RetryOnConflict(ctx, func() (int64, error) {
		loaded, err := store.Load(ctx, readTags...)
		if err != nil {
			return 0, err
		}
		state, err := command.Evolve(loaded)
		if err != nil {
			return 0, err
		}
		events, err := command.Decide(state, now)
		if err != nil {
			return 0, err
		}
		if LastPositionOf(command.RevisionTags(), loaded) > seen {
			return 0, ErrRevisionConflict
		}
		if len(events) == 0 {
			return seen, nil
		}
		saved, err := store.Save(ctx, NewSaveCondition(readTags, loaded, events), events)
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

// 1 回読み、判断して保存する（やり直さない）。ID の発行と同じ取引で読んで保存する登録のように、やり直しを取引の外で囲む操作が使う。
// 返すのは保存したイベント（保存しなければ空）
func ExecuteOnce[S any](
	ctx context.Context, store EventStore, command Command[S], now time.Time,
) ([]RecordedEvent, error) {
	readTags := readTagsOf(command)
	loaded, err := store.Load(ctx, readTags...)
	if err != nil {
		return nil, err
	}
	state, err := command.Evolve(loaded)
	if err != nil {
		return nil, err
	}
	events, err := command.Decide(state, now)
	if err != nil || len(events) == 0 {
		return nil, err
	}
	return store.Save(ctx, NewSaveCondition(readTags, loaded, events), events)
}
