package grantdeck

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 削除はすべての面を終えるので、性能・ライフサイクル・名前の持ち主のタグに書き、どれかが画面の見た時点より後に変わっていれば断る。
// 今の名前のタグは読む前に分からないが、持ち主のタグで読んだ名前のイベントに付いた版から書く（domain.WriteVersions）
func GrantDeckDeleteBoundary(grantDeckID ID) domain.Boundary[GrantDeckDeleteState] {
	writeTags := []domain.Tag{
		GrantDeckSpecTag(grantDeckID),
		GrantDeckLifecycleTag(grantDeckID),
		GrantDeckNameOwnerTag(grantDeckID),
	}
	return domain.NewBoundary(
		writeTags, nil,
		func(events []domain.RecordedEvent) (GrantDeckDeleteState, error) {
			return EvolveGrantDeckDelete(grantDeckID, events)
		},
	)
}

type GrantDeckDeleteCommand struct {
	GrantDeckID         ID
	DeletedByOperatorID operator.ID
}

// 削除は準備中かを見て、今の名前を手放す
type GrantDeckDeleteState struct {
	Status Status
	Name   Name
}

func EvolveGrantDeckDelete(grantDeckID ID, events []domain.RecordedEvent) (GrantDeckDeleteState, error) {
	status, err := existingStatus(grantDeckID, events)
	if err != nil {
		return GrantDeckDeleteState{}, err
	}
	current, registered, err := evolveCurrentName(grantDeckID, events)
	if err != nil {
		return GrantDeckDeleteState{}, err
	}
	// 登録は配布デッキと名前を 1 回で保存するので、配布デッキがあれば名前もある
	if !registered {
		return GrantDeckDeleteState{}, ErrInvalidGrantDeckNameState
	}
	return GrantDeckDeleteState{Status: status, Name: current}, nil
}

// 準備中だけ消せる（公開したものはスターターセットから使われうるため）。名前も手放す
func DecideGrantDeckDelete(
	state GrantDeckDeleteState, cmd GrantDeckDeleteCommand, now time.Time,
) ([]domain.Event, error) {
	if state.Status != StatusDraft {
		return nil, ErrNotDraft
	}
	event := &GrantDeckDeletedEvent{
		EventMeta:           domain.NewEventMeta(now),
		GrantDeckID:         cmd.GrantDeckID,
		Name:                state.Name,
		DeletedByOperatorID: cmd.DeletedByOperatorID,
	}
	return []domain.Event{event}, nil
}
