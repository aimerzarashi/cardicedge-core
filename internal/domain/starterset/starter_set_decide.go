package starterset

import (
	"slices"
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 変えても同じになる操作（同じ一覧・公開中にもう一度公開する等）は、イベントを作らない（画面の revision を古くしないため）

func DecideStarterSetRegister(state StarterSetState, cmd StarterSetRegisterCommand, now time.Time) ([]domain.Event, error) {
	s, ok := state.(UnregisteredStarterSet)
	if !ok {
		return nil, ErrInvalidStarterSetState
	}
	event := &StarterSetRegisteredEvent{EventMeta: domain.NewEventMeta(now), StarterSetID: s.ID, PublicID: cmd.PublicID, RegisteredByOperatorID: cmd.RegisteredByOperatorID}
	return []domain.Event{event}, nil
}

// ライフサイクルの状態によらず変えられ、状態を見ない（状態をほかの情報と依存させないため。core#227 の決定 D）。
// 外す → 割り当てるの順に出す。並べ替えだけでは差が出ない（一覧の順は割り当てた順のまま）
func DecideStarterSetSetGrantDecks(state StarterSetState, cmd StarterSetSetGrantDecksCommand, now time.Time) ([]domain.Event, error) {
	set, ok := state.(StarterSetGrantDecks)
	if !ok {
		return nil, ErrInvalidStarterSetState
	}
	if duplicated(cmd.GrantDeckIDs) {
		return nil, ErrAssignmentDuplicated
	}
	var events []domain.Event
	if unassigned := missingFrom(cmd.GrantDeckIDs, set.GrantDeckIDs); len(unassigned) > 0 {
		events = append(events, &StarterSetGrantDecksUnassignedEvent{
			EventMeta: domain.NewEventMeta(now), StarterSetID: set.ID, GrantDeckIDs: unassigned, UnassignedByOperatorID: cmd.ChangedByOperatorID,
		})
	}
	if assigned := missingFrom(set.GrantDeckIDs, cmd.GrantDeckIDs); len(assigned) > 0 {
		events = append(events, &StarterSetGrantDecksAssignedEvent{
			EventMeta: domain.NewEventMeta(now), StarterSetID: set.ID, GrantDeckIDs: assigned, AssignedByOperatorID: cmd.ChangedByOperatorID,
		})
	}
	return events, nil
}

// 状態を見ない理由と出し方は DecideStarterSetSetGrantDecks と同じ
func DecideStarterSetSetUnlockBoards(state StarterSetState, cmd StarterSetSetUnlockBoardsCommand, now time.Time) ([]domain.Event, error) {
	set, ok := state.(StarterSetUnlockBoards)
	if !ok {
		return nil, ErrInvalidStarterSetState
	}
	if duplicated(cmd.BoardIDs) {
		return nil, ErrAssignmentDuplicated
	}
	var events []domain.Event
	if unassigned := missingFrom(cmd.BoardIDs, set.BoardIDs); len(unassigned) > 0 {
		events = append(events, &StarterSetUnlockBoardsUnassignedEvent{
			EventMeta: domain.NewEventMeta(now), StarterSetID: set.ID, BoardIDs: unassigned, UnassignedByOperatorID: cmd.ChangedByOperatorID,
		})
	}
	if assigned := missingFrom(set.BoardIDs, cmd.BoardIDs); len(assigned) > 0 {
		events = append(events, &StarterSetUnlockBoardsAssignedEvent{
			EventMeta: domain.NewEventMeta(now), StarterSetID: set.ID, BoardIDs: assigned, AssignedByOperatorID: cmd.ChangedByOperatorID,
		})
	}
	return events, nil
}

// 状態を見ない理由と出し方は DecideStarterSetSetGrantDecks と同じ
func DecideStarterSetSetUnlockNPCAvatars(state StarterSetState, cmd StarterSetSetUnlockNPCAvatarsCommand, now time.Time) ([]domain.Event, error) {
	set, ok := state.(StarterSetUnlockNPCAvatars)
	if !ok {
		return nil, ErrInvalidStarterSetState
	}
	if duplicated(cmd.NPCAvatarIDs) {
		return nil, ErrAssignmentDuplicated
	}
	var events []domain.Event
	if unassigned := missingFrom(cmd.NPCAvatarIDs, set.NPCAvatarIDs); len(unassigned) > 0 {
		events = append(events, &StarterSetUnlockNPCAvatarsUnassignedEvent{
			EventMeta: domain.NewEventMeta(now), StarterSetID: set.ID, NPCAvatarIDs: unassigned, UnassignedByOperatorID: cmd.ChangedByOperatorID,
		})
	}
	if assigned := missingFrom(set.NPCAvatarIDs, cmd.NPCAvatarIDs); len(assigned) > 0 {
		events = append(events, &StarterSetUnlockNPCAvatarsAssignedEvent{
			EventMeta: domain.NewEventMeta(now), StarterSetID: set.ID, NPCAvatarIDs: assigned, AssignedByOperatorID: cmd.ChangedByOperatorID,
		})
	}
	return events, nil
}

// 公開に満たす中身の条件は持たない（配るデッキが要るかは使うとき（配布の流れ）に確かめる。core#227 の決定 H）。
// 公開中は同時に MaxPublished までで、公開の枠（すべてのスターターセットの公開と使用不可）を読んで確かめる（決定 J）
func DecideStarterSetPublish(lifecycle StarterSetState, publication StarterSetPublicationState, cmd StarterSetPublishCommand, now time.Time) ([]domain.Event, error) {
	set, ok := lifecycle.(StarterSetLifecycle)
	if !ok {
		return nil, ErrInvalidStarterSetState
	}
	_, changed, err := set.Status.Publish()
	if err != nil || !changed {
		return nil, err
	}
	if len(publication.PublishedStarterSetIDs) >= MaxPublished {
		return nil, ErrLimitReached
	}
	event := &StarterSetPublishedEvent{EventMeta: domain.NewEventMeta(now), StarterSetID: set.ID, PublishedByOperatorID: cmd.PublishedByOperatorID}
	return []domain.Event{event}, nil
}

// 使用不可のイベントは公開の枠のタグを持つので、公開の枠も読んで受け取る（保存の条件にそのタグの版が要るため）
func DecideStarterSetRetire(lifecycle StarterSetState, publication StarterSetPublicationState, cmd StarterSetRetireCommand, now time.Time) ([]domain.Event, error) {
	set, ok := lifecycle.(StarterSetLifecycle)
	if !ok {
		return nil, ErrInvalidStarterSetState
	}
	_, changed, err := set.Status.Retire()
	if err != nil || !changed {
		return nil, err
	}
	if !slices.Contains(publication.PublishedStarterSetIDs, set.ID) {
		return nil, ErrInvalidStarterSetPublicationState
	}
	event := &StarterSetRetiredEvent{EventMeta: domain.NewEventMeta(now), StarterSetID: set.ID, RetiredByOperatorID: cmd.RetiredByOperatorID}
	return []domain.Event{event}, nil
}

// 準備中だけ消せる（公開したものは game に写して配っているため）。削除はすべての面を終えるので、3 つの割り当て・
// ライフサイクルの状態・名簿（消すスターターセットの持ち主のタグで読んだもの。名前も手放す）を受け取る
func DecideStarterSetDelete(
	grantDecks, unlockBoards, unlockNPCAvatars, lifecycle StarterSetState, name StarterSetNameState, cmd StarterSetDeleteCommand, now time.Time,
) ([]domain.Event, error) {
	set, ok := grantDecks.(StarterSetGrantDecks)
	if !ok || !name.Registered {
		return nil, ErrInvalidStarterSetState
	}
	if _, ok := unlockBoards.(StarterSetUnlockBoards); !ok {
		return nil, ErrInvalidStarterSetState
	}
	if _, ok := unlockNPCAvatars.(StarterSetUnlockNPCAvatars); !ok {
		return nil, ErrInvalidStarterSetState
	}
	status, ok := lifecycle.(StarterSetLifecycle)
	if !ok {
		return nil, ErrInvalidStarterSetState
	}
	if status.Status != StatusDraft {
		return nil, ErrNotDraft
	}
	event := &StarterSetDeletedEvent{EventMeta: domain.NewEventMeta(now), StarterSetID: set.ID, Name: name.Current, DeletedByOperatorID: cmd.DeletedByOperatorID}
	return []domain.Event{event}, nil
}

// items のうち base に無いものを、items の順で返す
func missingFrom[T comparable](base, items []T) []T {
	var missing []T
	for _, item := range items {
		if !slices.Contains(base, item) {
			missing = append(missing, item)
		}
	}
	return missing
}

func duplicated[T comparable](items []T) bool {
	seen := make(map[T]bool, len(items))
	for _, item := range items {
		if seen[item] {
			return true
		}
		seen[item] = true
	}
	return false
}
