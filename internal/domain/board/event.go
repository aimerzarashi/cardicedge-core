package board

import (
	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

var (
	registeredEventName          = domain.NewEventName("BoardRegisteredEvent")
	layoutChangedEventName       = domain.NewEventName("BoardLayoutChangedEvent")
	defaultRulesChangedEventName = domain.NewEventName("BoardDefaultRulesChangedEvent")
	publishedEventName           = domain.NewEventName("BoardPublishedEvent")
	availabilityChangedEventName = domain.NewEventName("BoardAvailabilityChangedEvent")
	deletedEventName             = domain.NewEventName("BoardDeletedEvent")
	nameChangedEventName         = domain.NewEventName("BoardNameChangedEvent")
)

// ボードのイベントは、変える面のタグを付ける（登録はすべての面と名簿のタグ、レイアウトの変更はレイアウト、
// 既定のルールの変更は既定のルール、使用可否の変更は使用可否、公開は公開のタグ、削除はライフサイクルの状態と名簿のタグ、
// 名前の変更は名簿のタグ）
type Event interface {
	domain.Event
	isBoardEvent()
}

// 登録の直後の大きさと既定のルールを明示して持つ。DefaultSize や既定の値の定数を変えても、過去のボードの意味が変わらないため。
// 名前の登録を別のイベントにしないのは、1 回の登録は 1 つの事実で、分けると投影が 2 つのイベントの順に頼り、
// 名前のイベントでも revision を進める決まりが要ったため（core#230）
type RegisteredEvent struct {
	domain.EventMeta
	BoardID                ID
	PublicID               uuid.UUID
	Name                   Name
	Width                  Width
	Height                 Height
	DefaultRules           DefaultRules
	RegisteredByOperatorID operator.ID
}

func (*RegisteredEvent) isBoardEvent() {}

func (e *RegisteredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{
		LayoutSpecTag(e.BoardID),
		DefaultRulesSpecTag(e.BoardID),
		LifecycleTag(e.BoardID),
		AvailabilityTag(e.BoardID),
		NameTag(e.Name),
		NameOwnerTag(e.BoardID),
	}
}

func (*RegisteredEvent) EventType() domain.EventName {
	return registeredEventName
}

func (*RegisteredEvent) SchemaVersion() int {
	return 1
}

func decodeBoardRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &RegisteredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 1 回の操作で 1 つのイベントにし、前のレイアウトとの差分だけを持つ（npcdeck.NPCDeckCardCountsChangedEvent と同じ）。
// 属性もマスの一部なので、同じ座標で種類か属性が変わったら ChangedTiles に新しい種類と属性を入れる。
// どの一覧も y → x（つながり・対は a → b）の順。マスを消して切れたつながり・対も Disconnected・Unpaired に入る
// （前と後の集合の差なので、Evolve が消したマスのつながりを別に探さなくてよい）
type LayoutChangedEvent struct {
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

func (*LayoutChangedEvent) isBoardEvent() {}

func (e *LayoutChangedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{LayoutSpecTag(e.BoardID)}
}

func (*LayoutChangedEvent) EventType() domain.EventName {
	return layoutChangedEventName
}

func (*LayoutChangedEvent) SchemaVersion() int {
	return 1
}

func decodeBoardLayoutChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &LayoutChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 変えた後の全体を持つ。値が 9 つと小さいので、レイアウトのような差分にしない
type DefaultRulesChangedEvent struct {
	domain.EventMeta
	BoardID             ID
	DefaultRules        DefaultRules
	ChangedByOperatorID operator.ID
}

func (*DefaultRulesChangedEvent) isBoardEvent() {}

func (e *DefaultRulesChangedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{DefaultRulesSpecTag(e.BoardID)}
}

func (*DefaultRulesChangedEvent) EventType() domain.EventName {
	return defaultRulesChangedEventName
}

func (*DefaultRulesChangedEvent) SchemaVersion() int {
	return 1
}

func decodeBoardDefaultRulesChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &DefaultRulesChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 公開した時点の姿をまるごと持つ（Snapshot）。公開するたびに出し、game に渡すものはこのイベントだけから作る（core#231）。
// 参照先は ID だけを持ち、参照先の中身は参照先の公開のイベントから読む。
// Layout のまま持たないのは、中の値を外に出さない型で payload に書けないため
type PublishedEvent struct {
	domain.EventMeta
	BoardID               ID
	Name                  Name
	Availability          master.Availability
	Size                  Size
	Tiles                 []Tile
	Connections           []Connection
	Pairs                 []Pair
	DefaultRules          DefaultRules
	PublishedByOperatorID operator.ID
}

func (*PublishedEvent) isBoardEvent() {}

func (e *PublishedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{PublicationTag(e.BoardID)}
}

func (*PublishedEvent) EventType() domain.EventName {
	return publishedEventName
}

func (*PublishedEvent) SchemaVersion() int {
	return 1
}

func decodeBoardPublishedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &PublishedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 変えた後の使用可否を持つ。使用不可と使用可でイベントを分けないのは、持つ項目が同じで、値を変えるほかのイベントとそろうため（core#231）
type AvailabilityChangedEvent struct {
	domain.EventMeta
	BoardID             ID
	Availability        master.Availability
	ChangedByOperatorID operator.ID
}

func (*AvailabilityChangedEvent) isBoardEvent() {}

func (e *AvailabilityChangedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{AvailabilityTag(e.BoardID)}
}

func (*AvailabilityChangedEvent) EventType() domain.EventName {
	return availabilityChangedEventName
}

func (*AvailabilityChangedEvent) SchemaVersion() int {
	return 1
}

func decodeBoardAvailabilityChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &AvailabilityChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 削除は、以後の操作を止めることと名前を手放すことの両方なので、ライフサイクルの状態のタグと名簿のタグ（持ち主・今の名前）を付ける。
// 性能のタグ（レイアウト・既定のルール）を付けないのは、削除の後に性能は読まれず（有るかはライフサイクルで見る）、書く理由が無いため。
// 削除は性能のタグを書かないが、画面が見た後に中身が変わっていれば断るために、読んで比べる。
// 名前を持つのは、名前のタグを中身から決め、後でその名前を登録する操作に手放したことを見せるため
type DeletedEvent struct {
	domain.EventMeta
	BoardID             ID
	Name                Name
	DeletedByOperatorID operator.ID
}

func (*DeletedEvent) isBoardEvent() {}

func (e *DeletedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{
		LifecycleTag(e.BoardID),
		NameTag(e.Name),
		NameOwnerTag(e.BoardID),
	}
}

func (*DeletedEvent) EventType() domain.EventName {
	return deletedEventName
}

func (*DeletedEvent) SchemaVersion() int {
	return 1
}

func decodeBoardDeletedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &DeletedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 名簿の上で、このボードの名前を変えた事実。前の名前を持つのは、手放したことを前の名前のタグにも残すため
// （card.NameChangedEvent と同じ）
type NameChangedEvent struct {
	domain.EventMeta
	PreviousName        Name
	Name                Name
	BoardID             ID
	ChangedByOperatorID operator.ID
}

func (*NameChangedEvent) isBoardEvent() {}

// 比べ方をそろえると同じ名前への変更（書き方だけを直す）は、名前のタグを 1 つにする（同じタグを 1 つのイベントに 2 度書かないため）
func (e *NameChangedEvent) WriteTags() []domain.Tag {
	previous, next := NameTag(e.PreviousName), NameTag(e.Name)
	if previous == next {
		return []domain.Tag{next, NameOwnerTag(e.BoardID)}
	}
	return []domain.Tag{previous, next, NameOwnerTag(e.BoardID)}
}

func (*NameChangedEvent) EventType() domain.EventName {
	return nameChangedEventName
}

func (*NameChangedEvent) SchemaVersion() int {
	return 1
}

func decodeBoardNameChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &NameChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}
