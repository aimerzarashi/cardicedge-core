package readmodel

import (
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// npc_avatars.status の値。domain の npcavatar.Status を使わない理由は CardStatus と同じ
type NPCAvatarStatus string

const (
	NPCAvatarStatusDraft     NPCAvatarStatus = "draft"
	NPCAvatarStatusPublished NPCAvatarStatus = "published"
	NPCAvatarStatusRetired   NPCAvatarStatus = "retired"
)

// DB の status など、外から来た値を状態にする
func NewNPCAvatarStatus(value string) (NPCAvatarStatus, error) {
	status := NPCAvatarStatus(value)
	switch status {
	case NPCAvatarStatusDraft, NPCAvatarStatusPublished, NPCAvatarStatusRetired:
		return status, nil
	default:
		return "", fmt.Errorf("readmodel: unknown npc avatar status: %q", value)
	}
}

// npc_avatars の 1 行。個別の列（SortName・Status）は並べ替え・絞り込み用、Metadata は表示用
type NPCAvatar struct {
	NPCAvatarID uuid.UUID
	SortName    string
	Status      NPCAvatarStatus
	Metadata    NPCAvatarMetadata
	// イベントはオペレーターを内部 ID で持つため、内部 ID で持ち、書くときに公開 ID に引き直す
	RegisteredBy operator.ID
	UpdatedBy    operator.ID
	// 使うデッキ・思考パターン（割り当てた順）。イベントは内部 ID で持つため、内部 ID で持ち、書くときに公開 ID に引き直す
	NPCDeckIDs    []npcdeck.ID
	NPCMindsetIDs []npcmindset.ID
	// NPC のアバターが削除された。DB には持たず、投影が行を消すかを決めるのに使う
	Deleted bool
}

// 日時はイベントの発生時刻から作る（DB の現在時刻は使わない）
type NPCAvatarMetadata struct {
	ID     uuid.UUID       `json:"id"`
	Name   string          `json:"name"`
	Status NPCAvatarStatus `json:"status"`
	// 画面が変える操作に渡す値。NPC のアバターのタグか、その名前の名簿のイベントの最後の位置（domain_events.id）。
	// コマンドは操作ごとに違うタグを読んで比べるので、どのイベントでも進める
	Revision     int64     `json:"revision"`
	RegisteredAt time.Time `json:"registered_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	// 投影では空のまま。書くときに repository が RegisteredBy・UpdatedBy から公開 ID を入れる
	RegisteredBy uuid.UUID `json:"registered_by"`
	UpdatedBy    uuid.UUID `json:"updated_by"`
	// 使うデッキ・思考パターンの公開 ID（割り当てた順）。投影では空のまま。書くときに repository が NPCDeckIDs・NPCMindsetIDs から入れる
	Decks    []uuid.UUID `json:"decks"`
	Mindsets []uuid.UUID `json:"mindsets"`
}

// NPC のアバターのイベントだけを扱い、ほかは状態をそのまま返す。登録は空の状態に当てて行を作る。position はイベントの位置
func (state NPCAvatar) Evolve(position int64, event domain.Event) NPCAvatar {
	occurredAt := event.GetMeta().OccurredAt
	switch e := event.(type) {
	case *npcavatar.NPCAvatarRegisteredEvent:
		state = registeredNPCAvatar(e, position, occurredAt)
	case *npcavatar.NPCAvatarNameRegisteredEvent:
		// 名前は登録と同じ保存で書くので、日時も人も登録のものと同じ。revision は進める（名前の変更のコマンドが名簿の位置と比べるため）
		state.SortName = domain.NormalizeName(e.Name.String())
		state.Metadata.Name = e.Name.String()
		state.Metadata.Revision = position
	case *npcavatar.NPCAvatarNameChangedEvent:
		state.SortName = domain.NormalizeName(e.Name.String())
		state.Metadata.Name = e.Name.String()
		state = state.changed(position, occurredAt, e.ChangedByOperatorID)
	case *npcavatar.NPCAvatarDecksUnassignedEvent:
		state.NPCDeckIDs = slices.DeleteFunc(slices.Clone(state.NPCDeckIDs), func(id npcdeck.ID) bool { return slices.Contains(e.NPCDeckIDs, id) })
		state = state.changed(position, occurredAt, e.UnassignedByOperatorID)
	case *npcavatar.NPCAvatarDecksAssignedEvent:
		state.NPCDeckIDs = append(slices.Clone(state.NPCDeckIDs), e.NPCDeckIDs...)
		state = state.changed(position, occurredAt, e.AssignedByOperatorID)
	case *npcavatar.NPCAvatarMindsetsUnassignedEvent:
		state.NPCMindsetIDs = slices.DeleteFunc(slices.Clone(state.NPCMindsetIDs), func(id npcmindset.ID) bool { return slices.Contains(e.NPCMindsetIDs, id) })
		state = state.changed(position, occurredAt, e.UnassignedByOperatorID)
	case *npcavatar.NPCAvatarMindsetsAssignedEvent:
		state.NPCMindsetIDs = append(slices.Clone(state.NPCMindsetIDs), e.NPCMindsetIDs...)
		state = state.changed(position, occurredAt, e.AssignedByOperatorID)
	case *npcavatar.NPCAvatarPublishedEvent:
		state = state.changeStatus(NPCAvatarStatusPublished, position, occurredAt, e.PublishedByOperatorID)
	case *npcavatar.NPCAvatarRetiredEvent:
		state = state.changeStatus(NPCAvatarStatusRetired, position, occurredAt, e.RetiredByOperatorID)
	case *npcavatar.NPCAvatarDeletedEvent:
		state.Deleted = true
	}
	return state
}

// 名前は名簿のイベントで入る（登録のイベントは名前を持たない）。使うデッキ・思考パターンは空で始まる
func registeredNPCAvatar(e *npcavatar.NPCAvatarRegisteredEvent, position int64, occurredAt time.Time) NPCAvatar {
	return NPCAvatar{
		NPCAvatarID: e.PublicID,
		Status:      NPCAvatarStatusDraft,
		Metadata: NPCAvatarMetadata{
			ID: e.PublicID, Status: NPCAvatarStatusDraft, Revision: position,
			RegisteredAt: occurredAt, UpdatedAt: occurredAt,
		},
		RegisteredBy: e.RegisteredByOperatorID,
		UpdatedBy:    e.RegisteredByOperatorID,
	}
}

func (state NPCAvatar) changeStatus(status NPCAvatarStatus, position int64, occurredAt time.Time, by operator.ID) NPCAvatar {
	state.Status = status
	state.Metadata.Status = status
	return state.changed(position, occurredAt, by)
}

// 変えた操作の位置・日時・人を残す
func (state NPCAvatar) changed(position int64, occurredAt time.Time, by operator.ID) NPCAvatar {
	state.Metadata.Revision = position
	state.Metadata.UpdatedAt = occurredAt
	state.UpdatedBy = by
	return state
}
