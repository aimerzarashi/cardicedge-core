package operator

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 発行元のアカウント（iss, sub）を、メールアドレスの名簿に載ったオペレーターに紐づけた事実。
// アドレスを持つのは、メールアドレスの名簿がこのイベントで「紐づけ済み」を知るため（タグを中身から決める）
type OperatorAccountLinkedEvent struct {
	domain.EventMeta
	Email      Email
	Issuer     Issuer
	Subject    Subject
	OperatorID ID
}

var operatorAccountLinkedEventName = domain.NewEventName("OperatorAccountLinkedEvent")

func (*OperatorAccountLinkedEvent) isOperatorEvent() {}

func (e *OperatorAccountLinkedEvent) Account() Account {
	return Account{Issuer: e.Issuer, Subject: e.Subject}
}

// 「1 つの (iss, sub) は 1 人に」は (iss, sub) の名簿、「名簿のアドレスは 1 回だけ紐づけられる」はメールアドレスの名簿の決まりなので、
// 両方のタグを付ける。オペレーターのタグを付けないのは、紐づけの決まりがオペレーターの判断に入らないため（README の「境界の決め方」）
func (e *OperatorAccountLinkedEvent) WriteTags() []domain.Tag {
	return []domain.Tag{OperatorEmailTag(e.Email), OperatorAccountTag(e.Account())}
}

func (*OperatorAccountLinkedEvent) EventType() domain.EventName {
	return operatorAccountLinkedEventName
}

func (*OperatorAccountLinkedEvent) SchemaVersion() int {
	return 1
}

func decodeOperatorAccountLinkedEvent(meta domain.EventMeta, _ int, payload []byte) (domain.Event, error) {
	event := &OperatorAccountLinkedEvent{EventMeta: meta}
	if err := domain.UnmarshalPayload(payload, event); err != nil {
		return nil, err
	}
	return event, nil
}
