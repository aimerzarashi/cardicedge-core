package npcmindset

import (
	"time"

	"github.com/google/uuid"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 登録は思考パターンと名前を 1 つの事実として決める（登録のイベントと名前の登録のイベントを 1 回で保存する）。
// 重みは渡さず、既定の値（すべて 1）で登録する。ID は識別子を発行してから決まるので、登録は ID を発行した後にコマンドを作る
type RegisterCommand struct {
	NPCMindsetID           ID
	PublicID               uuid.UUID
	Name                   Name
	RegisteredByOperatorID operator.ID
}

// 登録は画面の revision と比べないが、自分の entity のタグ（登録のイベントが書く 2 つの重み・ライフサイクルと、
// 名前の登録が書く名前の持ち主）を revision のタグにそろえる
func (c RegisterCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{
		LifecycleTag(c.NPCMindsetID),
		ActionWeightsSpecTag(c.NPCMindsetID),
		CriterionWeightsSpecTag(c.NPCMindsetID),
		NameOwnerTag(c.NPCMindsetID),
	}
}

// 名前のタグには、ほかの思考パターンのイベントも載るので、revision と比べない
func (c RegisterCommand) ReferenceTags() []domain.Tag {
	return []domain.Tag{NameTag(c.Name)}
}

type RegisterState struct {
	Lifecycle Lifecycle
	// 名前をほかの思考パターンが使っている
	NameUsed bool
}

func (c RegisterCommand) Evolve(events []domain.RecordedEvent) (RegisterState, error) {
	lifecycle, err := EvolveLifecycle(c.NPCMindsetID, events)
	if err != nil {
		return RegisterState{}, err
	}
	// 自分の ID で名前を使っているのは、登録が済んでいるとき（Lifecycle で断る）だけなので、使っている思考パターンは見ない
	_, used, nameErr := evolveNameUse(c.Name, events)
	return RegisterState{Lifecycle: lifecycle, NameUsed: used}, nameErr
}

// 登録は、思考パターンの登録と名前の登録の 2 つのイベントを返す（1 つの事実なので 1 つの Decide にする）。
// 発行した ID の思考パターンがもう登録されている・削除されているのは、ID の使い回し（コードの誤り）
func (c RegisterCommand) Decide(state RegisterState, now time.Time) ([]domain.Event, error) {
	if _, ok := state.Lifecycle.(Unregistered); !ok {
		return nil, ErrInvalidNPCMindsetState
	}
	if state.NameUsed {
		return nil, ErrNameAlreadyRegistered
	}
	return []domain.Event{
		&RegisteredEvent{
			EventMeta:              domain.NewEventMeta(now),
			NPCMindsetID:           c.NPCMindsetID,
			PublicID:               c.PublicID,
			ActionWeights:          DefaultActionWeights(),
			CriterionWeights:       DefaultCriterionWeights(),
			RegisteredByOperatorID: c.RegisteredByOperatorID,
		},
		&NameRegisteredEvent{
			EventMeta:    domain.NewEventMeta(now),
			Name:         c.Name,
			NPCMindsetID: c.NPCMindsetID,
		},
	}, nil
}
