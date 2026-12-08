package readmodel

import (
	"time"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// operators の 1 行。個別の列（RegisteredAt・UpdatedAt）は並べ替え用、Metadata は表示用
type Operator struct {
	OperatorID   uuid.UUID
	RegisteredAt time.Time
	UpdatedAt    time.Time
	Metadata     OperatorMetadata
}

// 日時はイベントの発生時刻から作る（DB の現在時刻は使わない）。
// 配列は新しい順で、先頭が今の値。登録から変えた記録を残すため、今の値だけにしない
type OperatorMetadata struct {
	RegisteredAt time.Time         `json:"registered_at"`
	UpdatedAt    time.Time         `json:"updated_at"`
	Emails       []OperatorEmail   `json:"emails"`
	Subjects     []OperatorSubject `json:"subjects"`
}

type OperatorEmail struct {
	Email        string    `json:"email"`
	RegisteredAt time.Time `json:"registered_at"`
}

// 紐づけたときのアドレスも持つ。紐づけはアドレスの名簿を通して行うため、どのアドレスで紐づいたかを残す
type OperatorSubject struct {
	Email    string    `json:"email"`
	Issuer   string    `json:"issuer"`
	Subject  string    `json:"subject"`
	LinkedAt time.Time `json:"linked_at"`
}

// オペレーターのイベントだけを扱い、ほかは状態をそのまま返す。登録は空の状態に当てて行を作る
func (state Operator) Evolve(event domain.Event) Operator {
	occurredAt := event.GetMeta().OccurredAt
	switch e := event.(type) {
	case *operator.OperatorRegisteredEvent:
		state.OperatorID = e.PublicID
		state.RegisteredAt = occurredAt
		state.UpdatedAt = occurredAt
		state.Metadata = OperatorMetadata{
			RegisteredAt: occurredAt,
			UpdatedAt:    occurredAt,
			Emails:       []OperatorEmail{},
			Subjects:     []OperatorSubject{},
		}
	case *operator.OperatorEmailRegisteredEvent:
		state.Metadata.Emails = prepend(state.Metadata.Emails, OperatorEmail{Email: e.Email.String(), RegisteredAt: occurredAt})
		state = state.touched(occurredAt)
	case *operator.OperatorAccountLinkedEvent:
		state.Metadata.Subjects = prepend(state.Metadata.Subjects, OperatorSubject{
			Email: e.Email.String(), Issuer: e.Issuer.String(), Subject: e.Subject.String(), LinkedAt: occurredAt,
		})
		state = state.touched(occurredAt)
	}
	return state
}

func (state Operator) touched(at time.Time) Operator {
	state.UpdatedAt = at
	state.Metadata.UpdatedAt = at
	return state
}

// 元の配列を書き換えない（Evolve は状態を書き換えない）
func prepend[T any](values []T, value T) []T {
	return append([]T{value}, values...)
}
