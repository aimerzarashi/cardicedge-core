package studiorule

import (
	"github.com/google/uuid"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

var (
	registeredEventName       = domain.NewEventName("StudioRuleRegisteredEvent")
	boardSpecChangedEventName = domain.NewEventName("StudioRuleBoardSpecChangedEvent")
)

// ルールのイベントは、変える面のタグを付ける（登録はすべての面と名簿のタグ、spec の変更はその spec）
type Event interface {
	domain.Event
	isStudioRuleEvent()
}

// ID を payload に持つのは、タグを中身から決めるため（domain_events は entity の ID を持たない）。
// spec は既定の値を明示して持つので、spec のタグも付ける（spec の境界の始まり）。
// 名前の登録を別のイベントにしないのは、1 回の登録は 1 つの事実で、分けると投影が 2 つのイベントの順に頼り、
// 名前のイベントでも revision を進める決まりが要ったため（core#230）。名簿のタグは名前のタグだけで、持ち主のタグは持たない
// （名前を変える操作が無く、名前から持ち主はこのイベントで引けるため）
type RegisteredEvent struct {
	domain.EventMeta
	StudioRuleID ID
	PublicID     uuid.UUID
	Name         Name
	BoardSpec    BoardSpec
}

func (*RegisteredEvent) isStudioRuleEvent() {}

func (e *RegisteredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{
		LifecycleTag(e.StudioRuleID),
		BoardSpecTag(e.StudioRuleID),
		NameTag(e.Name),
	}
}

func (*RegisteredEvent) EventType() domain.EventName {
	return registeredEventName
}

func (*RegisteredEvent) SchemaVersion() int {
	return 1
}

// payload の形を変えるときは SchemaVersion を上げ、ここで古い版を読み替える（1.0.0 までは版を上げずに書き直す）
func decodeStudioRuleRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &RegisteredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 変えた後のボードの spec の全体を持つ
type BoardSpecChangedEvent struct {
	domain.EventMeta
	StudioRuleID        ID
	BoardSpec           BoardSpec
	ChangedByOperatorID operator.ID
}

func (*BoardSpecChangedEvent) isStudioRuleEvent() {}

func (e *BoardSpecChangedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{BoardSpecTag(e.StudioRuleID)}
}

func (*BoardSpecChangedEvent) EventType() domain.EventName {
	return boardSpecChangedEventName
}

func (*BoardSpecChangedEvent) SchemaVersion() int {
	return 1
}

func decodeStudioRuleBoardSpecChangedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &BoardSpecChangedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}
