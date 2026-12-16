package grantdeck

import (
	"time"

	"github.com/google/uuid"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 登録の境界。書くタグは、発行した ID の性能・ライフサイクル・名前の持ち主のタグと、名前のタグ。
// ID は識別子を発行してから決まるので、登録は ID を発行した後に境界を作る
func RegisterBoundary(grantDeckID ID, name Name) domain.Boundary[RegisterState] {
	writeTags := []domain.Tag{
		SpecTag(grantDeckID),
		LifecycleTag(grantDeckID),
		NameTag(name),
		NameOwnerTag(grantDeckID),
	}
	return domain.NewBoundary(
		writeTags, nil,
		func(events []domain.RecordedEvent) (RegisterState, error) {
			return EvolveRegister(grantDeckID, name, events)
		},
	)
}

// 登録は配布デッキと名前を 1 つの事実として決める（登録のイベントと名前の登録のイベントを 1 回で保存する）
type RegisterCommand struct {
	GrantDeckID            ID
	PublicID               uuid.UUID
	Name                   Name
	RegisteredByOperatorID operator.ID
}

type RegisterState struct {
	// 発行した ID の配布デッキがもう登録されている（ID の使い回しで、コードの誤り）
	Registered bool
	// 名前をほかの配布デッキが使っている
	NameUsed bool
}

func EvolveRegister(grantDeckID ID, name Name, events []domain.RecordedEvent) (RegisterState, error) {
	_, registered, err := evolveCards(grantDeckID, events)
	if err != nil {
		return RegisterState{}, err
	}
	// 自分の ID で名前を使っているのは、登録が済んでいるとき（Registered で断る）だけなので、使っている配布デッキは見ない
	_, used, err := evolveNameUse(name, events)
	if err != nil {
		return RegisterState{}, err
	}
	return RegisterState{Registered: registered, NameUsed: used}, nil
}

// 登録は、配布デッキの登録と名前の登録の 2 つのイベントを返す（1 つの事実なので 1 つの Decide にする）
func DecideRegister(
	state RegisterState, cmd RegisterCommand, now time.Time,
) ([]domain.Event, error) {
	if state.Registered {
		return nil, ErrInvalidGrantDeckState
	}
	if state.NameUsed {
		return nil, ErrNameAlreadyRegistered
	}
	return []domain.Event{
		&RegisteredEvent{
			EventMeta:              domain.NewEventMeta(now),
			GrantDeckID:            cmd.GrantDeckID,
			PublicID:               cmd.PublicID,
			RegisteredByOperatorID: cmd.RegisteredByOperatorID,
		},
		&NameRegisteredEvent{
			EventMeta:   domain.NewEventMeta(now),
			Name:        cmd.Name,
			GrantDeckID: cmd.GrantDeckID,
		},
	}, nil
}
