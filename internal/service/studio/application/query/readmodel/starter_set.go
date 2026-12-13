package readmodel

import (
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/starterset"
)

// starter_sets.status の値。domain の starterset.Status を使わない理由は CardStatus と同じ
type StarterSetStatus string

const (
	StarterSetStatusDraft     StarterSetStatus = "draft"
	StarterSetStatusPublished StarterSetStatus = "published"
	StarterSetStatusRetired   StarterSetStatus = "retired"
)

// DB の status など、外から来た値を状態にする
func NewStarterSetStatus(value string) (StarterSetStatus, error) {
	status := StarterSetStatus(value)
	switch status {
	case StarterSetStatusDraft, StarterSetStatusPublished, StarterSetStatusRetired:
		return status, nil
	default:
		return "", fmt.Errorf("readmodel: unknown starter set status: %q", value)
	}
}

// starter_sets の 1 行。個別の列（SortName・Status）は並べ替え・絞り込み用、Metadata は表示用
type StarterSet struct {
	StarterSetID uuid.UUID
	SortName     string
	Status       StarterSetStatus
	Metadata     StarterSetMetadata
	// イベントはオペレーターを内部 ID で持つため、内部 ID で持ち、書くときに公開 ID に引き直す
	RegisteredBy operator.ID
	UpdatedBy    operator.ID
	// 配るデッキ・解放するボード・解放する NPC のアバター（割り当てた順）。イベントは内部 ID で持つため、内部 ID で持ち、書くときに公開 ID に引き直す
	GrantDeckIDs []grantdeck.ID
	BoardIDs     []board.ID
	NPCAvatarIDs []npcavatar.ID
	// スターターセットが削除された。DB には持たず、投影が行を消すかを決めるのに使う
	Deleted bool
}

// 日時はイベントの発生時刻から作る（DB の現在時刻は使わない）
type StarterSetMetadata struct {
	ID     uuid.UUID        `json:"id"`
	Name   string           `json:"name"`
	Status StarterSetStatus `json:"status"`
	// 画面が変える操作に渡す値。スターターセットのタグか、その名前の名簿のイベントの最後の位置（domain_events.id）。
	// コマンドは操作ごとに違うタグを読んで比べるので、どのイベントでも進める
	Revision     int64     `json:"revision"`
	RegisteredAt time.Time `json:"registered_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	// 投影では空のまま。書くときに repository が RegisteredBy・UpdatedBy から公開 ID を入れる
	RegisteredBy uuid.UUID `json:"registered_by"`
	UpdatedBy    uuid.UUID `json:"updated_by"`
	// 配るデッキ・解放するボード・解放する NPC のアバターの公開 ID（割り当てた順）。投影では空のまま。
	// 書くときに repository が GrantDeckIDs・BoardIDs・NPCAvatarIDs から入れる
	GrantDecks       []uuid.UUID `json:"grant_decks"`
	UnlockBoards     []uuid.UUID `json:"unlock_boards"`
	UnlockNPCAvatars []uuid.UUID `json:"unlock_npc_avatars"`
}

// スターターセットのイベントだけを扱い、ほかは状態をそのまま返す。登録は空の状態に当てて行を作る。position はイベントの位置。
// 公開・使用不可は公開の枠のタグも持つが、行はそのイベントが指すセットのものだけを変える
func (state StarterSet) Evolve(position int64, event domain.Event) StarterSet {
	occurredAt := event.GetMeta().OccurredAt
	switch e := event.(type) {
	case *starterset.StarterSetRegisteredEvent:
		state = registeredStarterSet(e, position, occurredAt)
	case *starterset.StarterSetNameRegisteredEvent:
		// 名前は登録と同じ保存で書くので、日時も人も登録のものと同じ。revision は進める（名前の変更のコマンドが名簿の位置と比べるため）
		state.SortName = domain.NormalizeName(e.Name.String())
		state.Metadata.Name = e.Name.String()
		state.Metadata.Revision = position
	case *starterset.StarterSetNameChangedEvent:
		state.SortName = domain.NormalizeName(e.Name.String())
		state.Metadata.Name = e.Name.String()
		state = state.changed(position, occurredAt, e.ChangedByOperatorID)
	case *starterset.StarterSetGrantDecksUnassignedEvent:
		state.GrantDeckIDs = slices.DeleteFunc(slices.Clone(state.GrantDeckIDs), func(id grantdeck.ID) bool { return slices.Contains(e.GrantDeckIDs, id) })
		state = state.changed(position, occurredAt, e.UnassignedByOperatorID)
	case *starterset.StarterSetGrantDecksAssignedEvent:
		state.GrantDeckIDs = append(slices.Clone(state.GrantDeckIDs), e.GrantDeckIDs...)
		state = state.changed(position, occurredAt, e.AssignedByOperatorID)
	case *starterset.StarterSetUnlockBoardsUnassignedEvent:
		state.BoardIDs = slices.DeleteFunc(slices.Clone(state.BoardIDs), func(id board.ID) bool { return slices.Contains(e.BoardIDs, id) })
		state = state.changed(position, occurredAt, e.UnassignedByOperatorID)
	case *starterset.StarterSetUnlockBoardsAssignedEvent:
		state.BoardIDs = append(slices.Clone(state.BoardIDs), e.BoardIDs...)
		state = state.changed(position, occurredAt, e.AssignedByOperatorID)
	case *starterset.StarterSetUnlockNPCAvatarsUnassignedEvent:
		state.NPCAvatarIDs = slices.DeleteFunc(slices.Clone(state.NPCAvatarIDs), func(id npcavatar.ID) bool { return slices.Contains(e.NPCAvatarIDs, id) })
		state = state.changed(position, occurredAt, e.UnassignedByOperatorID)
	case *starterset.StarterSetUnlockNPCAvatarsAssignedEvent:
		state.NPCAvatarIDs = append(slices.Clone(state.NPCAvatarIDs), e.NPCAvatarIDs...)
		state = state.changed(position, occurredAt, e.AssignedByOperatorID)
	case *starterset.StarterSetPublishedEvent:
		state = state.changeStatus(StarterSetStatusPublished, position, occurredAt, e.PublishedByOperatorID)
	case *starterset.StarterSetRetiredEvent:
		state = state.changeStatus(StarterSetStatusRetired, position, occurredAt, e.RetiredByOperatorID)
	case *starterset.StarterSetDeletedEvent:
		state.Deleted = true
	}
	return state
}

// 名前は名簿のイベントで入る（登録のイベントは名前を持たない）。3 つの割り当ては空で始まる
func registeredStarterSet(e *starterset.StarterSetRegisteredEvent, position int64, occurredAt time.Time) StarterSet {
	return StarterSet{
		StarterSetID: e.PublicID,
		Status:       StarterSetStatusDraft,
		Metadata: StarterSetMetadata{
			ID: e.PublicID, Status: StarterSetStatusDraft, Revision: position,
			RegisteredAt: occurredAt, UpdatedAt: occurredAt,
		},
		RegisteredBy: e.RegisteredByOperatorID,
		UpdatedBy:    e.RegisteredByOperatorID,
	}
}

func (state StarterSet) changeStatus(status StarterSetStatus, position int64, occurredAt time.Time, by operator.ID) StarterSet {
	state.Status = status
	state.Metadata.Status = status
	return state.changed(position, occurredAt, by)
}

// 変えた操作の位置・日時・人を残す
func (state StarterSet) changed(position int64, occurredAt time.Time, by operator.ID) StarterSet {
	state.Metadata.Revision = position
	state.Metadata.UpdatedAt = occurredAt
	state.UpdatedBy = by
	return state
}
