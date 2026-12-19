package starterset

import (
	"time"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 3 つの割り当ては空で始まる。登録はスターターセットと名前を 1 つの事実として決める（名前も持つ登録のイベント 1 つ）。
// ID は識別子を発行してから決まるので、登録は ID を発行した後にコマンドを作る
type RegisterCommand struct {
	StarterSetID           ID
	PublicID               uuid.UUID
	Name                   Name
	RegisteredByOperatorID operator.ID
}

// 登録は画面の revision と比べないが、自分の entity のタグ（登録のイベントが書く 3 つの割り当て・ライフサイクル・使用可否・
// 名前の持ち主）を revision のタグにそろえる
func (c RegisterCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{
		UnlockPresetDecksSpecTag(c.StarterSetID),
		UnlockBoardsSpecTag(c.StarterSetID),
		UnlockNPCAvatarsSpecTag(c.StarterSetID),
		LifecycleTag(c.StarterSetID),
		AvailabilityTag(c.StarterSetID),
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
			Name:                   c.Name,
			RegisteredByOperatorID: c.RegisteredByOperatorID,
		},
	}, nil
}
