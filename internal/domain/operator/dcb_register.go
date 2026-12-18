package operator

import (
	"time"

	"github.com/google/uuid"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// オペレーターの登録と名簿への登録は 1 つの事実なので、1 つの Decide が 2 つのイベントを返す。
// ID と公開 ID は、識別子の発行で先に取る
type RegisterCommand struct {
	OperatorID ID
	PublicID   uuid.UUID
	Email      Email
}

// 登録は画面の revision と比べないが、自分の entity のタグ（登録のイベントが書くライフサイクル）を revision のタグにそろえる
func (c RegisterCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{LifecycleTag(c.OperatorID)}
}

// アドレスのタグには、ほかのオペレーターのイベントも載るので、revision と比べない
func (c RegisterCommand) ReferenceTags() []domain.Tag {
	return []domain.Tag{EmailTag(c.Email)}
}

type RegisterState struct {
	Lifecycle Lifecycle
	// メールアドレスを、もうほかのオペレーターが使っているか
	EmailUsed bool
}

func (c RegisterCommand) Evolve(events []domain.RecordedEvent) (RegisterState, error) {
	lifecycle, err := EvolveLifecycle(c.OperatorID, events)
	if err != nil {
		return RegisterState{}, err
	}
	roster, rosterErr := evolveEmailRoster(c.Email, events)
	return RegisterState{Lifecycle: lifecycle, EmailUsed: roster.registered}, rosterErr
}

// 発行した ID のオペレーターがもう登録されているのは、ID の使い回し（コードの誤り）
func (c RegisterCommand) Decide(state RegisterState, now time.Time) ([]domain.Event, error) {
	if _, ok := state.Lifecycle.(Unregistered); !ok {
		return nil, ErrInvalidOperatorState
	}
	if state.EmailUsed {
		return nil, ErrEmailAlreadyRegistered
	}
	return []domain.Event{
		&RegisteredEvent{
			EventMeta:  domain.NewEventMeta(now),
			OperatorID: c.OperatorID,
			PublicID:   c.PublicID,
		},
		&EmailRegisteredEvent{
			EventMeta:  domain.NewEventMeta(now),
			Email:      c.Email,
			OperatorID: c.OperatorID,
		},
	}, nil
}
