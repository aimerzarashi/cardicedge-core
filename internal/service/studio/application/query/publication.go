package query

import (
	"context"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
)

// マスタの種類。値は command.MasterKind と同じ（読む側と書く側を互いに依存させないため、型は分ける）
type MasterKind string

const (
	MasterKindCard       MasterKind = "card"
	MasterKindPresetDeck MasterKind = "preset_deck"
	MasterKindNPCDeck    MasterKind = "npc_deck"
	MasterKindBoard      MasterKind = "board"
	MasterKindNPCMindset MasterKind = "npc_mindset"
	MasterKindNPCAvatar  MasterKind = "npc_avatar"
	MasterKindStarterSet MasterKind = "starter_set"
)

// 公開の候補（未公開か、最後の公開の後に変更のあるマスタ）
type PublishCandidate struct {
	Kind         MasterKind
	ID           uuid.UUID
	Name         string
	Availability readmodel.Availability
	Publication  readmodel.Publication
	Revision     int64
}

type ListPublishCandidatesFunc func(ctx context.Context) ([]PublishCandidate, error)

type PublicationHandler struct {
	listCandidates ListPublishCandidatesFunc
}

func NewPublicationHandler(listCandidates ListPublishCandidatesFunc) *PublicationHandler {
	return &PublicationHandler{listCandidates: listCandidates}
}

// 種類の順、同じ種類の中は名前の順
func (q *PublicationHandler) Candidates(ctx context.Context) ([]PublishCandidate, error) {
	return q.listCandidates(ctx)
}
