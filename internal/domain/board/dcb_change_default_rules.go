package board

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 既定のルールの全体を変える（レイアウトとは別の操作。格子とは別に見直す値で、小さなフォームで扱えるため）。
// 決まりは DefaultRules を作る時点で守っている
type ChangeDefaultRulesCommand struct {
	BoardID             ID
	DefaultRules        DefaultRules
	ChangedByOperatorID operator.ID
}

// 書くのは既定のルールのタグだけだが、ライフサイクルのタグも読んで、画面が見た後に削除されていれば断る。
// レイアウトのタグは読まない（互いの revision を古くしない）
func (c ChangeDefaultRulesCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{LifecycleTag(c.BoardID), DefaultRulesSpecTag(c.BoardID)}
}

func (c ChangeDefaultRulesCommand) ReferenceTags() []domain.Tag {
	return nil
}

type ChangeDefaultRulesState struct {
	Lifecycle    Lifecycle
	DefaultRules DefaultRules
}

func (c ChangeDefaultRulesCommand) Evolve(events []domain.RecordedEvent) (ChangeDefaultRulesState, error) {
	lifecycle, err := EvolveLifecycle(c.BoardID, events)
	if err != nil {
		return ChangeDefaultRulesState{}, err
	}
	defaultRules, rulesErr := evolveDefaultRules(c.BoardID, events)
	return ChangeDefaultRulesState{Lifecycle: lifecycle, DefaultRules: defaultRules}, rulesErr
}

// 既定のルールのタグを持つイベントだけを当てて、今の既定のルールを作る。登録していなければ空（有るかはライフサイクルで見る）
func evolveDefaultRules(boardID ID, events []domain.RecordedEvent) (DefaultRules, error) {
	var defaultRules DefaultRules
	tag := DefaultRulesSpecTag(boardID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *RegisteredEvent:
			defaultRules = e.DefaultRules
		case *DefaultRulesChangedEvent:
			defaultRules = e.DefaultRules
		default:
			return DefaultRules{}, ErrInvalidBoardState
		}
	}
	return defaultRules, nil
}

// 状態を見ない理由は ChangeLayoutCommand と同じ。同じ値ならイベントを作らない（画面の revision を古くしないため）
func (c ChangeDefaultRulesCommand) Decide(state ChangeDefaultRulesState, now time.Time) ([]domain.Event, error) {
	if _, err := requireRegistered(state.Lifecycle); err != nil {
		return nil, err
	}
	if state.DefaultRules == c.DefaultRules {
		return nil, nil
	}
	event := &DefaultRulesChangedEvent{
		EventMeta:           domain.NewEventMeta(now),
		BoardID:             c.BoardID,
		DefaultRules:        c.DefaultRules,
		ChangedByOperatorID: c.ChangedByOperatorID,
	}
	return []domain.Event{event}, nil
}
