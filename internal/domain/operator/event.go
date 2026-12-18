package operator

import (
	"github.com/google/uuid"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

var (
	registeredEventName    = domain.NewEventName("OperatorRegisteredEvent")
	accountLinkedEventName = domain.NewEventName("OperatorAccountLinkedEvent")
)

// オペレーターのイベントは、登録がライフサイクルの状態とメールアドレスの名簿のタグを付け、紐づけがメールアドレスと
// (iss, sub) の名簿のタグを付ける
type Event interface {
	domain.Event
	isOperatorEvent()
}

// ID を payload に持つのは、タグを中身から決めるため（domain_events は entity の ID を持たない）。
// メールアドレスの登録を別のイベントにしないのは、1 回の登録は 1 つの事実で、分けると投影が 2 つのイベントの順に頼り、
// アドレスのイベントでも revision を進める決まりが要ったため（core#230）
type RegisteredEvent struct {
	domain.EventMeta
	OperatorID ID
	PublicID   uuid.UUID
	Email      Email
}

func (*RegisteredEvent) isOperatorEvent() {}

func (e *RegisteredEvent) WriteTags() []domain.Tag {
	return []domain.Tag{
		LifecycleTag(e.OperatorID),
		EmailTag(e.Email),
	}
}

func (*RegisteredEvent) EventType() domain.EventName {
	return registeredEventName
}

func (*RegisteredEvent) SchemaVersion() int {
	return 1
}

// payload の形を変えるときは SchemaVersion を上げ、ここで古い版を読み替える（1.0.0 までは版を上げずに書き直す）
func decodeOperatorRegisteredEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &RegisteredEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}

// 発行元のアカウント（iss, sub）を、メールアドレスの名簿に載ったオペレーターに紐づけた事実。
// アドレスを持つのは、メールアドレスの名簿がこのイベントで「紐づけ済み」を知るため（タグを中身から決める）
type AccountLinkedEvent struct {
	domain.EventMeta
	Email      Email
	Issuer     Issuer
	Subject    Subject
	OperatorID ID
}

func (*AccountLinkedEvent) isOperatorEvent() {}

func (e *AccountLinkedEvent) Account() Account {
	return Account{Issuer: e.Issuer, Subject: e.Subject}
}

// 「1 つの (iss, sub) は 1 人に」は (iss, sub) の名簿、「名簿のアドレスは 1 回だけ紐づけられる」はメールアドレスの名簿の決まりなので、
// 両方のタグを付ける。オペレーターのタグを付けないのは、紐づけの決まりがオペレーターの判断に入らないため（README の「境界の決め方」）
func (e *AccountLinkedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{EmailTag(e.Email), AccountTag(e.Account())}
}

func (*AccountLinkedEvent) EventType() domain.EventName {
	return accountLinkedEventName
}

func (*AccountLinkedEvent) SchemaVersion() int {
	return 1
}

func decodeOperatorAccountLinkedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &AccountLinkedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}
