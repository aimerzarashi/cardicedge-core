package board

import (
	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// ボードのイベントは、変える面のタグを付ける（登録はレイアウト・既定のルール・ライフサイクルの状態、レイアウトの変更はレイアウト、
// 既定のルールの変更は既定のルール、公開・使用不可はライフサイクルの状態、削除はそれらと名簿のタグ）。名前は名簿の事実
// （BoardNameRegisteredEvent）なので持たない
type BoardEvent interface {
	domain.Event
	isBoardEvent()
}

// 登録の直後の大きさと既定のルールを明示して持つ。DefaultSize や既定の値の定数を変えても、過去のボードの意味が変わらないため
type BoardRegisteredEvent struct {
	domain.EventMeta
	BoardID                ID
	PublicID               uuid.UUID
	Width                  Width
	Height                 Height
	DefaultRules           DefaultRules
	RegisteredByOperatorID operator.ID
}

var boardRegisteredEventName = domain.NewEventName("BoardRegisteredEvent")

func (*BoardRegisteredEvent) isBoardEvent() {}

func (e *BoardRegisteredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{BoardLayoutSpecTag(e.BoardID), BoardDefaultRulesSpecTag(e.BoardID), BoardLifecycleTag(e.BoardID)}
}

func (*BoardRegisteredEvent) EventType() domain.EventName {
	return boardRegisteredEventName
}

func (*BoardRegisteredEvent) SchemaVersion() int {
	return 1
}

func decodeBoardRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &BoardRegisteredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 1 回の操作で 1 つのイベントにし、前のレイアウトとの差分だけを持つ（npcdeck.NPCDeckCardCountsChangedEvent と同じ）。
// 属性もマスの一部なので、同じ座標で種類か属性が変わったら ChangedTiles に新しい種類と属性を入れる。
// どの一覧も y → x（つながり・対は a → b）の順。マスを消して切れたつながり・対も Disconnected・Unpaired に入る
// （前と後の集合の差なので、Evolve が消したマスのつながりを別に探さなくてよい）
type BoardLayoutChangedEvent struct {
	domain.EventMeta
	BoardID ID
	// 変えた後の大きさ。変わらなくても持つ（変わったときだけ持つと、null を許す項目になるため）
	Size                Size
	PlacedTiles         []Tile
	RemovedTiles        []Position
	ChangedTiles        []Tile
	Connected           []Connection
	Disconnected        []Connection
	Paired              []Pair
	Unpaired            []Pair
	ChangedByOperatorID operator.ID
}

var boardLayoutChangedEventName = domain.NewEventName("BoardLayoutChangedEvent")

func (*BoardLayoutChangedEvent) isBoardEvent() {}

func (e *BoardLayoutChangedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{BoardLayoutSpecTag(e.BoardID)}
}

func (*BoardLayoutChangedEvent) EventType() domain.EventName {
	return boardLayoutChangedEventName
}

func (*BoardLayoutChangedEvent) SchemaVersion() int {
	return 1
}

func decodeBoardLayoutChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &BoardLayoutChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 変えた後の全体を持つ。値が 9 つと小さいので、レイアウトのような差分にしない
type BoardDefaultRulesChangedEvent struct {
	domain.EventMeta
	BoardID             ID
	DefaultRules        DefaultRules
	ChangedByOperatorID operator.ID
}

var boardDefaultRulesChangedEventName = domain.NewEventName("BoardDefaultRulesChangedEvent")

func (*BoardDefaultRulesChangedEvent) isBoardEvent() {}

func (e *BoardDefaultRulesChangedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{BoardDefaultRulesSpecTag(e.BoardID)}
}

func (*BoardDefaultRulesChangedEvent) EventType() domain.EventName {
	return boardDefaultRulesChangedEventName
}

func (*BoardDefaultRulesChangedEvent) SchemaVersion() int {
	return 1
}

func decodeBoardDefaultRulesChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &BoardDefaultRulesChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

type BoardPublishedEvent struct {
	domain.EventMeta
	BoardID               ID
	PublishedByOperatorID operator.ID
}

var boardPublishedEventName = domain.NewEventName("BoardPublishedEvent")

func (*BoardPublishedEvent) isBoardEvent() {}

func (e *BoardPublishedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{BoardLifecycleTag(e.BoardID)}
}

func (*BoardPublishedEvent) EventType() domain.EventName {
	return boardPublishedEventName
}

func (*BoardPublishedEvent) SchemaVersion() int {
	return 1
}

func decodeBoardPublishedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &BoardPublishedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

type BoardRetiredEvent struct {
	domain.EventMeta
	BoardID             ID
	RetiredByOperatorID operator.ID
}

var boardRetiredEventName = domain.NewEventName("BoardRetiredEvent")

func (*BoardRetiredEvent) isBoardEvent() {}

func (e *BoardRetiredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{BoardLifecycleTag(e.BoardID)}
}

func (*BoardRetiredEvent) EventType() domain.EventName {
	return boardRetiredEventName
}

func (*BoardRetiredEvent) SchemaVersion() int {
	return 1
}

func decodeBoardRetiredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &BoardRetiredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 削除は、以後の操作を止めることと名前を手放すことの両方なので、すべての面のタグと名簿のタグ（持ち主・今の名前）を付ける。
// 名前を持つのは、名前のタグを中身から決め、後でその名前を登録する操作に手放したことを見せるため
type BoardDeletedEvent struct {
	domain.EventMeta
	BoardID             ID
	Name                Name
	DeletedByOperatorID operator.ID
}

var boardDeletedEventName = domain.NewEventName("BoardDeletedEvent")

func (*BoardDeletedEvent) isBoardEvent() {}

func (e *BoardDeletedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{
		BoardLayoutSpecTag(e.BoardID), BoardDefaultRulesSpecTag(e.BoardID), BoardLifecycleTag(e.BoardID),
		BoardNameTag(e.Name), BoardNameOwnerTag(e.BoardID),
	}
}

func (*BoardDeletedEvent) EventType() domain.EventName {
	return boardDeletedEventName
}

func (*BoardDeletedEvent) SchemaVersion() int {
	return 1
}

func decodeBoardDeletedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &BoardDeletedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}
