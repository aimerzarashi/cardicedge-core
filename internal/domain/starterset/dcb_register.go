package starterset

import (
	"time"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 3 つの割り当ては空で始まる。登録はスターターセットと名前を 1 つの事実として決める（登録のイベントと名前の登録のイベントを
// 1 回で保存する）。ID は識別子を発行してから決まるので、登録は ID を発行した後にコマンドを作る
type RegisterCommand struct {
	StarterSetID           ID
	PublicID               uuid.UUID
	Name                   Name
	RegisteredByOperatorID operator.ID
}

// 登録は画面の revision と比べないが、自分の entity のタグ（登録のイベントが書く 3 つの割り当て・ライフサイクルと、
// 名前の登録が書く名前の持ち主）を revision のタグにそろえる
func (c RegisterCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{
		GrantDecksSpecTag(c.StarterSetID),
		UnlockBoardsSpecTag(c.StarterSetID),
		UnlockNPCAvatarsSpecTag(c.StarterSetID),
		LifecycleTag(c.StarterSetID),
		NameOwnerTag(c.StarterSetID),
	}
}

// 名前のタグには、ほかのスターターセットのイベントも載るので、revision と比べない
func (c RegisterCommand) ReferenceTags() []domain.Tag {
	return []domain.Tag{NameTag(c.Name)}
}

type RegisterState struct {
	Lifecycle Lifecycle
	// 名前をほかのスターターセットが使っている
	NameUsed bool
}

func (c RegisterCommand) Evolve(events []domain.RecordedEvent) (RegisterState, error) {
	lifecycle, err := EvolveLifecycle(c.StarterSetID, events)
	if err != nil {
		return RegisterState{}, err
	}
	// 自分の ID で名前を使っているのは、登録が済んでいるとき（Lifecycle で断る）だけなので、使っているスターターセットは見ない
	_, used, nameErr := evolveNameUse(c.Name, events)
	return RegisterState{Lifecycle: lifecycle, NameUsed: used}, nameErr
}

// 登録は、スターターセットの登録と名前の登録の 2 つのイベントを返す（1 つの事実なので 1 つの Decide にする）。
// 発行した ID のスターターセットがもう登録されている・削除されているのは、ID の使い回し（コードの誤り）
func (c RegisterCommand) Decide(state RegisterState, now time.Time) ([]domain.Event, error) {
	if _, ok := state.Lifecycle.(Unregistered); !ok {
		return nil, ErrInvalidStarterSetState
	}
	if state.NameUsed {
		return nil, ErrNameAlreadyRegistered
	}
	return []domain.Event{
		&RegisteredEvent{
			EventMeta:              domain.NewEventMeta(now),
			StarterSetID:           c.StarterSetID,
			PublicID:               c.PublicID,
			RegisteredByOperatorID: c.RegisteredByOperatorID,
		},
		&NameRegisteredEvent{
			EventMeta:    domain.NewEventMeta(now),
			Name:         c.Name,
			StarterSetID: c.StarterSetID,
		},
	}, nil
}
