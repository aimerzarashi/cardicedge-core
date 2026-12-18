package gamerule

import (
	"time"

	"github.com/google/uuid"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 登録はルールと名前を 1 つの事実として決める（登録のイベントと名前の登録のイベントを 1 回で保存する）。
// 入力は名前だけで、spec は既定の値で始め、変更のコマンドで入れる（2026-12-12 オーナー。core#223）。
// ID は識別子を発行してから決まるので、登録は ID を発行した後にコマンドを作る
type RegisterCommand struct {
	GameRuleID ID
	PublicID   uuid.UUID
	Name       Name
}

// 登録は画面の revision と比べないが、自分の entity のタグ（登録のイベントが書くライフサイクルと 2 つの spec）を revision のタグにそろえる
func (c RegisterCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{LifecycleTag(c.GameRuleID), PlayerSpecTag(c.GameRuleID), MatchSpecTag(c.GameRuleID)}
}

// 名前のタグには、ほかのルールのイベントも載るので、revision と比べない
func (c RegisterCommand) ReferenceTags() []domain.Tag {
	return []domain.Tag{NameTag(c.Name)}
}

type RegisterState struct {
	Lifecycle Lifecycle
	// 名前をほかのルールが使っている
	NameUsed bool
}

func (c RegisterCommand) Evolve(events []domain.RecordedEvent) (RegisterState, error) {
	lifecycle, err := EvolveLifecycle(c.GameRuleID, events)
	if err != nil {
		return RegisterState{}, err
	}
	// 自分の ID で名前を使っているのは、登録が済んでいるとき（Lifecycle で断る）だけなので、使っているルールは見ない
	nameUser, nameErr := EvolveNameUser(c.Name, events)
	return RegisterState{Lifecycle: lifecycle, NameUsed: nameUser.Used}, nameErr
}

// ルールのイベントは既定の spec を明示して持つ（既定の値を後で変えても、登録したルールの値が変わらないため）。
// 発行した ID のルールがもう登録されているのは、ID の使い回し（コードの誤り）
func (c RegisterCommand) Decide(state RegisterState, now time.Time) ([]domain.Event, error) {
	if _, ok := state.Lifecycle.(Unregistered); !ok {
		return nil, ErrInvalidGameRuleState
	}
	if state.NameUsed {
		return nil, ErrNameAlreadyRegistered
	}
	return []domain.Event{
		&RegisteredEvent{
			EventMeta:  domain.NewEventMeta(now),
			GameRuleID: c.GameRuleID,
			PublicID:   c.PublicID,
			PlayerSpec: DefaultPlayerSpec(),
			MatchSpec:  DefaultMatchSpec(),
		},
		&NameRegisteredEvent{
			EventMeta:  domain.NewEventMeta(now),
			Name:       c.Name,
			GameRuleID: c.GameRuleID,
		},
	}, nil
}
