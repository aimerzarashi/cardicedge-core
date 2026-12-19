package npcdeck

import (
	"time"

	"github.com/google/uuid"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 登録は NPC のデッキと名前を 1 つの事実として決める（名前も持つ登録のイベント 1 つ）。
// ID は識別子を発行してから決まるので、登録は ID を発行した後にコマンドを作る
type RegisterCommand struct {
	NPCDeckID              ID
	PublicID               uuid.UUID
	Name                   Name
	RegisteredByOperatorID operator.ID
}

// 登録は画面の revision と比べないが、自分の entity のタグ（登録のイベントが書く性能・ライフサイクル・使用可否・名前の持ち主）を
// revision のタグにそろえる
func (c RegisterCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{
		LifecycleTag(c.NPCDeckID),
		AvailabilityTag(c.NPCDeckID),
		SpecTag(c.NPCDeckID),
		NameOwnerTag(c.NPCDeckID),
	}
}

// 名前のタグには、ほかの NPC のデッキのイベントも載るので、revision と比べない
func (c RegisterCommand) ReferenceTags() []domain.Tag {
	return []domain.Tag{NameTag(c.Name)}
}

type RegisterState struct {
	Lifecycle Lifecycle
	// 名前をほかの NPC のデッキが使っている
	NameUsed bool
}

func (c RegisterCommand) Evolve(events []domain.RecordedEvent) (RegisterState, error) {
	lifecycle, err := EvolveLifecycle(c.NPCDeckID, events)
	if err != nil {
		return RegisterState{}, err
	}
	// 自分の ID で名前を使っているのは、登録が済んでいるとき（Lifecycle で断る）だけなので、使っている NPC のデッキは見ない
	_, used, nameErr := evolveNameUse(c.Name, events)
	return RegisterState{Lifecycle: lifecycle, NameUsed: used}, nameErr
}

// 発行した ID の NPC のデッキがもう登録されている・削除されているのは、ID の使い回し（コードの誤り）
func (c RegisterCommand) Decide(state RegisterState, now time.Time) ([]domain.Event, error) {
	if _, ok := state.Lifecycle.(Unregistered); !ok {
		return nil, ErrInvalidNPCDeckState
	}
	if state.NameUsed {
		return nil, ErrNameAlreadyRegistered
	}
	return []domain.Event{
		&RegisteredEvent{
			EventMeta:              domain.NewEventMeta(now),
			NPCDeckID:              c.NPCDeckID,
			PublicID:               c.PublicID,
			Name:                   c.Name,
			RegisteredByOperatorID: c.RegisteredByOperatorID,
		},
	}, nil
}
