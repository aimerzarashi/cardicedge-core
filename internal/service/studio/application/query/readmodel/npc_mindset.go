package readmodel

import (
	"fmt"
	"time"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/matchaction"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// npc_mindsets.status の値。domain の npcmindset.Status を使わない理由は CardStatus と同じ
type NPCMindsetStatus string

const (
	NPCMindsetStatusDraft     NPCMindsetStatus = "draft"
	NPCMindsetStatusPublished NPCMindsetStatus = "published"
	NPCMindsetStatusRetired   NPCMindsetStatus = "retired"
)

// DB の status など、外から来た値を状態にする
func NewNPCMindsetStatus(value string) (NPCMindsetStatus, error) {
	status := NPCMindsetStatus(value)
	switch status {
	case NPCMindsetStatusDraft, NPCMindsetStatusPublished, NPCMindsetStatusRetired:
		return status, nil
	default:
		return "", fmt.Errorf("readmodel: unknown npc mindset status: %q", value)
	}
}

// npc_mindsets の 1 行。個別の列（SortName・Status）は並べ替え・絞り込み用、Metadata は表示用
type NPCMindset struct {
	NPCMindsetID uuid.UUID
	SortName     string
	Status       NPCMindsetStatus
	Metadata     NPCMindsetMetadata
	// イベントはオペレーターを内部 ID で持つため、内部 ID で持ち、書くときに公開 ID に引き直す
	RegisteredBy operator.ID
	UpdatedBy    operator.ID
	// 思考パターンが削除された。DB には持たず、投影が行を消すかを決めるのに使う
	Deleted bool
}

// 日時はイベントの発生時刻から作る（DB の現在時刻は使わない）
type NPCMindsetMetadata struct {
	ID     uuid.UUID        `json:"id"`
	Name   string           `json:"name"`
	Status NPCMindsetStatus `json:"status"`
	// 画面が変える操作に渡す値。思考パターンのタグか、その思考パターンの名前の名簿のイベントの最後の位置（domain_events.id）。
	// コマンドは操作ごとに違うタグを読んで比べるので、どのイベントでも進める
	Revision int64 `json:"revision"`
	// 行動の種類ごとの重み（JSON のキーは行動の種類の値。種類のすべてを持つ）と、採点基準ごとの重み（基準のすべてを持つ）。
	// game もこの形を契約として読む（make publish-master がそのまま写す）
	ActionWeights    map[matchaction.Action]int   `json:"action_weights"`
	CriterionWeights map[npcmindset.Criterion]int `json:"criterion_weights"`
	RegisteredAt     time.Time                    `json:"registered_at"`
	UpdatedAt        time.Time                    `json:"updated_at"`
	// 投影では空のまま。書くときに repository が RegisteredBy・UpdatedBy から公開 ID を入れる
	RegisteredBy uuid.UUID `json:"registered_by"`
	UpdatedBy    uuid.UUID `json:"updated_by"`
}

// 思考パターンのイベントだけを扱い、ほかは状態をそのまま返す。登録は空の状態に当てて行を作る。position はイベントの位置
func (state NPCMindset) Evolve(position int64, event domain.Event) NPCMindset {
	occurredAt := event.GetMeta().OccurredAt
	switch e := event.(type) {
	case *npcmindset.NPCMindsetRegisteredEvent:
		state = registeredNPCMindset(e, position, occurredAt)
	case *npcmindset.NPCMindsetNameRegisteredEvent:
		// 名前は登録と同じ保存で書くので、日時も人も登録のものと同じ。revision は進める（名前の変更のコマンドが名簿の位置と比べるため）
		state.SortName = domain.NormalizeName(e.Name.String())
		state.Metadata.Name = e.Name.String()
		state.Metadata.Revision = position
	case *npcmindset.NPCMindsetNameChangedEvent:
		state.SortName = domain.NormalizeName(e.Name.String())
		state.Metadata.Name = e.Name.String()
		state = state.changed(position, occurredAt, e.ChangedByOperatorID)
	case *npcmindset.NPCMindsetActionWeightsChangedEvent:
		state.Metadata.ActionWeights = actionWeightValues(e.ActionWeights)
		state = state.changed(position, occurredAt, e.ChangedByOperatorID)
	case *npcmindset.NPCMindsetCriterionWeightsChangedEvent:
		state.Metadata.CriterionWeights = criterionWeightValues(e.CriterionWeights)
		state = state.changed(position, occurredAt, e.ChangedByOperatorID)
	case *npcmindset.NPCMindsetPublishedEvent:
		state = state.changeStatus(NPCMindsetStatusPublished, position, occurredAt, e.PublishedByOperatorID)
	case *npcmindset.NPCMindsetRetiredEvent:
		state = state.changeStatus(NPCMindsetStatusRetired, position, occurredAt, e.RetiredByOperatorID)
	case *npcmindset.NPCMindsetDeletedEvent:
		state.Deleted = true
	}
	return state
}

// 名前は名簿のイベントで入る（登録のイベントは名前を持たない）
func registeredNPCMindset(e *npcmindset.NPCMindsetRegisteredEvent, position int64, occurredAt time.Time) NPCMindset {
	return NPCMindset{
		NPCMindsetID: e.PublicID,
		Status:       NPCMindsetStatusDraft,
		Metadata: NPCMindsetMetadata{
			ID: e.PublicID, Status: NPCMindsetStatusDraft, Revision: position,
			ActionWeights: actionWeightValues(e.ActionWeights), CriterionWeights: criterionWeightValues(e.CriterionWeights),
			RegisteredAt: occurredAt, UpdatedAt: occurredAt,
		},
		RegisteredBy: e.RegisteredByOperatorID,
		UpdatedBy:    e.RegisteredByOperatorID,
	}
}

// 重みは JSON の読み書きで確かめない表示用の値なので、素の整数で持つ
func actionWeightValues(weights npcmindset.ActionWeights) map[matchaction.Action]int {
	values := make(map[matchaction.Action]int, len(weights))
	for action, weight := range weights {
		values[action] = weight.Int()
	}
	return values
}

func criterionWeightValues(weights npcmindset.CriterionWeights) map[npcmindset.Criterion]int {
	values := make(map[npcmindset.Criterion]int, len(weights))
	for criterion, weight := range weights {
		values[criterion] = weight.Int()
	}
	return values
}

func (state NPCMindset) changeStatus(status NPCMindsetStatus, position int64, occurredAt time.Time, by operator.ID) NPCMindset {
	state.Status = status
	state.Metadata.Status = status
	return state.changed(position, occurredAt, by)
}

// 変えた操作の位置・日時・人を残す
func (state NPCMindset) changed(position int64, occurredAt time.Time, by operator.ID) NPCMindset {
	state.Metadata.Revision = position
	state.Metadata.UpdatedAt = occurredAt
	state.UpdatedBy = by
	return state
}
