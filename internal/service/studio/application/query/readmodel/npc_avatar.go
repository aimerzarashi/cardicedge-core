package readmodel

import (
	"slices"
	"time"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// npc_avatars の 1 行。個別の列（SortName・Availability・Publication）は並べ替え・絞り込み用、Metadata は表示用
type NPCAvatar struct {
	NPCAvatarID  uuid.UUID
	SortName     string
	Availability Availability
	Publication  Publication
	Metadata     NPCAvatarMetadata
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
	ID           uuid.UUID    `json:"id"`
	Name         string       `json:"name"`
	Availability Availability `json:"availability"`
	Publication  Publication  `json:"publication"`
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
	case *npcavatar.RegisteredEvent:
		state = registeredNPCAvatar(e, position, occurredAt)
	case *npcavatar.NameChangedEvent:
		state.SortName = domain.NormalizeName(e.Name.String())
		state.Metadata.Name = e.Name.String()
		state = state.changed(position, occurredAt, e.ChangedByOperatorID)
	case *npcavatar.DecksUnassignedEvent:
		state.NPCDeckIDs = slices.DeleteFunc(slices.Clone(state.NPCDeckIDs), func(id npcdeck.ID) bool { return slices.Contains(e.NPCDeckIDs, id) })
		state = state.changed(position, occurredAt, e.UnassignedByOperatorID)
	case *npcavatar.DecksAssignedEvent:
		state.NPCDeckIDs = append(slices.Clone(state.NPCDeckIDs), e.NPCDeckIDs...)
		state = state.changed(position, occurredAt, e.AssignedByOperatorID)
	case *npcavatar.MindsetsUnassignedEvent:
		state.NPCMindsetIDs = slices.DeleteFunc(slices.Clone(state.NPCMindsetIDs), func(id npcmindset.ID) bool { return slices.Contains(e.NPCMindsetIDs, id) })
		state = state.changed(position, occurredAt, e.UnassignedByOperatorID)
	case *npcavatar.MindsetsAssignedEvent:
		state.NPCMindsetIDs = append(slices.Clone(state.NPCMindsetIDs), e.NPCMindsetIDs...)
		state = state.changed(position, occurredAt, e.AssignedByOperatorID)
	case *npcavatar.PublishedEvent:
		state = state.published(position, occurredAt, e.PublishedByOperatorID)
	case *npcavatar.AvailabilityChangedEvent:
		state = state.availabilityChanged(Availability(e.Availability), position, occurredAt, e.ChangedByOperatorID)
	case *npcavatar.DeletedEvent:
		state.Deleted = true
	}
	return state
}

// 使うデッキ・思考パターンは空で始まる
func registeredNPCAvatar(e *npcavatar.RegisteredEvent, position int64, occurredAt time.Time) NPCAvatar {
	return NPCAvatar{
		NPCAvatarID:  e.PublicID,
		SortName:     domain.NormalizeName(e.Name.String()),
		Availability: AvailabilityAvailable,
		Publication:  PublicationUnpublished,
		Metadata: NPCAvatarMetadata{
			ID: e.PublicID, Name: e.Name.String(), Availability: AvailabilityAvailable, Publication: PublicationUnpublished,
			Revision:     position,
			RegisteredAt: occurredAt, UpdatedAt: occurredAt,
		},
		RegisteredBy: e.RegisteredByOperatorID,
		UpdatedBy:    e.RegisteredByOperatorID,
	}
}

func (state NPCAvatar) availabilityChanged(availability Availability, position int64, occurredAt time.Time, by operator.ID) NPCAvatar {
	state.Availability = availability
	state.Metadata.Availability = availability
	return state.changed(position, occurredAt, by)
}

// 公開も revision を進める（画面は、操作が返した revision まで投影が追いつくのを待つため）
func (state NPCAvatar) published(position int64, occurredAt time.Time, by operator.ID) NPCAvatar {
	state = state.changed(position, occurredAt, by)
	state.Publication = PublicationPublished
	state.Metadata.Publication = PublicationPublished
	return state
}

// 変えた操作の位置・日時・人を残す
func (state NPCAvatar) changed(position int64, occurredAt time.Time, by operator.ID) NPCAvatar {
	state.Publication = state.Publication.afterChange()
	state.Metadata.Publication = state.Publication
	state.Metadata.Revision = position
	state.Metadata.UpdatedAt = occurredAt
	state.UpdatedBy = by
	return state
}
