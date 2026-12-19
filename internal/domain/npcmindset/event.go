package npcmindset

import (
	"github.com/google/uuid"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

var (
	registeredEventName              = domain.NewEventName("NPCMindsetRegisteredEvent")
	actionWeightsChangedEventName    = domain.NewEventName("NPCMindsetActionWeightsChangedEvent")
	criterionWeightsChangedEventName = domain.NewEventName("NPCMindsetCriterionWeightsChangedEvent")
	publishedEventName               = domain.NewEventName("NPCMindsetPublishedEvent")
	availabilityChangedEventName     = domain.NewEventName("NPCMindsetAvailabilityChangedEvent")
	deletedEventName                 = domain.NewEventName("NPCMindsetDeletedEvent")
	nameChangedEventName             = domain.NewEventName("NPCMindsetNameChangedEvent")
)

// 思考パターンのイベントは、変える面のタグを付ける（登録はすべての面と名簿のタグ、重みの変更はそれぞれの重み、
// 使用可否の変更は使用可否、公開は公開のタグ、削除はライフサイクルの状態と名簿のタグ、名前の変更は名簿のタグ）
type Event interface {
	domain.Event
	isNPCMindsetEvent()
}

// 登録したときの重み（既定の値）を明示して持つ。既定の値を後で変えても、過去の登録のイベントから作る状態が変わらないようにするため
// （ボードの既定のルール・カードの性能の登録のイベントと同じ）。
// 名前の登録を別のイベントにしないのは、1 回の登録は 1 つの事実で、分けると投影が 2 つのイベントの順に頼り、
// 名前のイベントでも revision を進める決まりが要ったため（core#230）
type RegisteredEvent struct {
	domain.EventMeta
	NPCMindsetID           ID
	PublicID               uuid.UUID
	Name                   Name
	ActionWeights          ActionWeights
	CriterionWeights       CriterionWeights
	RegisteredByOperatorID operator.ID
}

func (*RegisteredEvent) isNPCMindsetEvent() {}

func (e *RegisteredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{
		ActionWeightsSpecTag(e.NPCMindsetID),
		CriterionWeightsSpecTag(e.NPCMindsetID),
		LifecycleTag(e.NPCMindsetID),
		AvailabilityTag(e.NPCMindsetID),
		NameTag(e.Name),
		NameOwnerTag(e.NPCMindsetID),
	}
}

func (*RegisteredEvent) EventType() domain.EventName {
	return registeredEventName
}

func (*RegisteredEvent) SchemaVersion() int {
	return 1
}

func decodeNPCMindsetRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &RegisteredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 変えた後の重みのすべて（差分にしない。重みは 19 個・3 個と少なく、変えた後の値がそのまま読めるため）
type ActionWeightsChangedEvent struct {
	domain.EventMeta
	NPCMindsetID        ID
	ActionWeights       ActionWeights
	ChangedByOperatorID operator.ID
}

func (*ActionWeightsChangedEvent) isNPCMindsetEvent() {}

func (e *ActionWeightsChangedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{ActionWeightsSpecTag(e.NPCMindsetID)}
}

func (*ActionWeightsChangedEvent) EventType() domain.EventName {
	return actionWeightsChangedEventName
}

func (*ActionWeightsChangedEvent) SchemaVersion() int {
	return 1
}

func decodeNPCMindsetActionWeightsChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &ActionWeightsChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 持ち方は ActionWeightsChangedEvent と同じ
type CriterionWeightsChangedEvent struct {
	domain.EventMeta
	NPCMindsetID        ID
	CriterionWeights    CriterionWeights
	ChangedByOperatorID operator.ID
}

func (*CriterionWeightsChangedEvent) isNPCMindsetEvent() {}

func (e *CriterionWeightsChangedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{CriterionWeightsSpecTag(e.NPCMindsetID)}
}

func (*CriterionWeightsChangedEvent) EventType() domain.EventName {
	return criterionWeightsChangedEventName
}

func (*CriterionWeightsChangedEvent) SchemaVersion() int {
	return 1
}

func decodeNPCMindsetCriterionWeightsChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &CriterionWeightsChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 公開した時点の姿をまるごと持つ（Snapshot）。公開するたびに出し、game に渡すものはこのイベントだけから作る（core#231）。
// 参照先は ID だけを持ち、参照先の中身は参照先の公開のイベントから読む
type PublishedEvent struct {
	domain.EventMeta
	NPCMindsetID          ID
	Name                  Name
	Availability          master.Availability
	ActionWeights         ActionWeights
	CriterionWeights      CriterionWeights
	PublishedByOperatorID operator.ID
}

func (*PublishedEvent) isNPCMindsetEvent() {}

func (e *PublishedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{PublicationTag(e.NPCMindsetID)}
}

func (*PublishedEvent) EventType() domain.EventName {
	return publishedEventName
}

func (*PublishedEvent) SchemaVersion() int {
	return 1
}

func decodeNPCMindsetPublishedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &PublishedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 変えた後の使用可否を持つ。使用不可と使用可でイベントを分けないのは、持つ項目が同じで、値を変えるほかのイベントとそろうため（core#231）
type AvailabilityChangedEvent struct {
	domain.EventMeta
	NPCMindsetID        ID
	Availability        master.Availability
	ChangedByOperatorID operator.ID
}

func (*AvailabilityChangedEvent) isNPCMindsetEvent() {}

func (e *AvailabilityChangedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{AvailabilityTag(e.NPCMindsetID)}
}

func (*AvailabilityChangedEvent) EventType() domain.EventName {
	return availabilityChangedEventName
}

func (*AvailabilityChangedEvent) SchemaVersion() int {
	return 1
}

func decodeNPCMindsetAvailabilityChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &AvailabilityChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 削除は、以後の操作を止めることと名前を手放すことの両方なので、ライフサイクルの状態のタグと名簿のタグ（持ち主・今の名前）を付ける。
// 性能のタグを付けないのは、削除の後に性能は読まれず（有るかはライフサイクルで見る）、書く理由が無いため。
// 削除は性能のタグを書かないが、画面が見た後に中身が変わっていれば断るために、読んで比べる。
// 名前を持つのは、名前のタグを中身から決め、後でその名前を登録する操作に手放したことを見せるため
type DeletedEvent struct {
	domain.EventMeta
	NPCMindsetID        ID
	Name                Name
	DeletedByOperatorID operator.ID
}

func (*DeletedEvent) isNPCMindsetEvent() {}

func (e *DeletedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{
		LifecycleTag(e.NPCMindsetID),
		NameTag(e.Name),
		NameOwnerTag(e.NPCMindsetID),
	}
}

func (*DeletedEvent) EventType() domain.EventName {
	return deletedEventName
}

func (*DeletedEvent) SchemaVersion() int {
	return 1
}

func decodeNPCMindsetDeletedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &DeletedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 名簿の上で、この思考パターンの名前を変えた事実。前の名前を持つのは、手放したことを前の名前のタグにも残すため
// （card.NameChangedEvent と同じ）
type NameChangedEvent struct {
	domain.EventMeta
	PreviousName        Name
	Name                Name
	NPCMindsetID        ID
	ChangedByOperatorID operator.ID
}

func (*NameChangedEvent) isNPCMindsetEvent() {}

// 比べ方をそろえると同じ名前への変更（書き方だけを直す）は、名前のタグを 1 つにする（同じタグを 1 つのイベントに 2 度書かないため）
func (e *NameChangedEvent) WriteTags() []domain.Tag {
	previous, next := NameTag(e.PreviousName), NameTag(e.Name)
	if previous == next {
		return []domain.Tag{next, NameOwnerTag(e.NPCMindsetID)}
	}
	return []domain.Tag{previous, next, NameOwnerTag(e.NPCMindsetID)}
}

func (*NameChangedEvent) EventType() domain.EventName {
	return nameChangedEventName
}

func (*NameChangedEvent) SchemaVersion() int {
	return 1
}

func decodeNPCMindsetNameChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &NameChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}
