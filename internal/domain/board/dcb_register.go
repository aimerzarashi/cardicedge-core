package board

import (
	"time"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 形は四角形、大きさは DefaultSize を Rules の範囲に収めた値、マスもつながりも無い準備中になる。名前も同じ 1 つの事実として載せる
// （登録のイベントと名前の登録のイベントを 1 回で保存する）。範囲は、ドメインが既定の値を読まず、コマンドを動かす側が
// studio_rules を読んで渡す。ID は識別子を発行してから決まるので、登録は ID を発行した後にコマンドを作る
type RegisterCommand struct {
	BoardID                ID
	PublicID               uuid.UUID
	Name                   Name
	Rules                  SizeRange
	RegisteredByOperatorID operator.ID
}

// 登録は画面の revision と比べないが、自分の entity のタグ（登録のイベントが書くレイアウト・既定のルール・ライフサイクルと、
// 名前の登録が書く名前の持ち主）を revision のタグにそろえる
func (c RegisterCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{
		LifecycleTag(c.BoardID), LayoutSpecTag(c.BoardID), DefaultRulesSpecTag(c.BoardID), NameOwnerTag(c.BoardID),
	}
}

// 名前のタグには、ほかのボードのイベントも載るので、revision と比べない
func (c RegisterCommand) ReferenceTags() []domain.Tag {
	return []domain.Tag{NameTag(c.Name)}
}

type RegisterState struct {
	Lifecycle Lifecycle
	// 名前をほかのボードが使っている
	NameUsed bool
}

func (c RegisterCommand) Evolve(events []domain.RecordedEvent) (RegisterState, error) {
	lifecycle, err := EvolveLifecycle(c.BoardID, events)
	if err != nil {
		return RegisterState{}, err
	}
	// 自分の ID で名前を使っているのは、登録が済んでいるとき（Lifecycle で断る）だけなので、使っているボードは見ない
	_, used, nameErr := evolveNameUse(c.Name, events)
	return RegisterState{Lifecycle: lifecycle, NameUsed: used}, nameErr
}

// 登録は、ボードの登録と名前の登録の 2 つのイベントを返す（1 つの事実なので 1 つの Decide にする）。
// 発行した ID のボードがもう登録されている・削除されているのは、ID の使い回し（コードの誤り）
func (c RegisterCommand) Decide(state RegisterState, now time.Time) ([]domain.Event, error) {
	if _, ok := state.Lifecycle.(Unregistered); !ok {
		return nil, ErrInvalidBoardState
	}
	if state.NameUsed {
		return nil, ErrNameAlreadyRegistered
	}
	width, widthErr := NewWidth(c.Rules.Clamp(DefaultSize), c.Rules)
	if widthErr != nil {
		return nil, widthErr
	}
	height, heightErr := NewHeight(c.Rules.Clamp(DefaultSize), c.Rules)
	if heightErr != nil {
		return nil, heightErr
	}
	return []domain.Event{
		&RegisteredEvent{
			EventMeta:              domain.NewEventMeta(now),
			BoardID:                c.BoardID,
			PublicID:               c.PublicID,
			Width:                  width,
			Height:                 height,
			DefaultRules:           InitialDefaultRules(),
			RegisteredByOperatorID: c.RegisteredByOperatorID,
		},
		&NameRegisteredEvent{
			EventMeta: domain.NewEventMeta(now),
			Name:      c.Name,
			BoardID:   c.BoardID,
		},
	}, nil
}
