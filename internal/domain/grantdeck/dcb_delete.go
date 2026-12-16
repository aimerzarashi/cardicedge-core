package grantdeck

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 削除はすべての面を終えるので、性能・ライフサイクル・名前の持ち主のタグに書き、どれかが画面の見た時点より後に変わっていれば断る。
// 今の名前のタグは読む前に分からないが、持ち主のタグで読んだ名前のイベントに付いた版から書く（domain.WriteVersions）
func DeleteBoundary(grantDeckID ID) domain.Boundary[DeleteState] {
	writeTags := []domain.Tag{
		SpecTag(grantDeckID),
		LifecycleTag(grantDeckID),
		NameOwnerTag(grantDeckID),
	}
	return domain.NewBoundary(
		writeTags, nil,
		func(events []domain.RecordedEvent) (DeleteState, error) {
			return EvolveDelete(grantDeckID, events)
		},
	)
}

type DeleteCommand struct {
	GrantDeckID         ID
	DeletedByOperatorID operator.ID
}

// 削除は準備中かを見て、今の名前を手放す
type DeleteState struct {
	Status Status
	Name   Name
}

func EvolveDelete(grantDeckID ID, events []domain.RecordedEvent) (DeleteState, error) {
	status, err := existingStatus(grantDeckID, events)
	if err != nil {
		return DeleteState{}, err
	}
	current, registered, err := evolveCurrentName(grantDeckID, events)
	if err != nil {
		return DeleteState{}, err
	}
	// 登録は配布デッキと名前を 1 回で保存するので、配布デッキがあれば名前もある
	if !registered {
		return DeleteState{}, ErrInvalidGrantDeckNameState
	}
	return DeleteState{Status: status, Name: current}, nil
}

// 準備中だけ消せる（公開したものはスターターセットから使われうるため）。名前も手放す
func DecideDelete(
	state DeleteState, cmd DeleteCommand, now time.Time,
) ([]domain.Event, error) {
	if state.Status != StatusDraft {
		return nil, ErrNotDraft
	}
	event := &DeletedEvent{
		EventMeta:           domain.NewEventMeta(now),
		GrantDeckID:         cmd.GrantDeckID,
		Name:                state.Name,
		DeletedByOperatorID: cmd.DeletedByOperatorID,
	}
	return []domain.Event{event}, nil
}
