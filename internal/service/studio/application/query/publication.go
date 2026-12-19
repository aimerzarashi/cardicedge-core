package query

import (
	"context"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/starterset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/input"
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

// 公開のページに並べるマスタ。公開済みのものは、絞り込みで求めたときだけ入る
type PublishCandidate struct {
	Kind         MasterKind
	ID           uuid.UUID
	Name         string
	Availability readmodel.Availability
	Publication  readmodel.Publication
	Revision     int64
}

// Kinds が nil なら絞り込まず、Publications が nil なら defaultPublishCandidatePublications。空のリストは入力の誤り（CardFilter と同じ）
type PublishCandidateFilter struct {
	NameContains *string
	Kinds        []MasterKind
	Publications []readmodel.Publication
}

// 読み出しの関数に渡す条件。値は application 層で確かめ・正規化した後のもの
type ListPublishCandidatesCondition struct {
	NameContains string
	Kinds        []MasterKind
	Publications []readmodel.Publication
}

type ListPublishCandidatesFunc func(ctx context.Context, condition ListPublishCandidatesCondition) ([]PublishCandidate, error)

// 種類をまたいで探すので、一番長い名前を持てる種類に合わせる。選んだ種類に合わせると、種類を変えただけで同じ名前が誤りになる
const maxPublishCandidateNameLength = max(
	card.MaxNameLength, presetdeck.MaxNameLength, npcdeck.MaxNameLength, board.MaxNameLength,
	npcmindset.MaxNameLength, npcavatar.MaxNameLength, starterset.MaxNameLength,
)

// ほかの一覧のように「指定が無ければすべて」にしないのは、公開する作業で、公開しなくてよいものに埋もれないようにするため
func defaultPublishCandidatePublications() []readmodel.Publication {
	return []readmodel.Publication{readmodel.PublicationUnpublished, readmodel.PublicationChanged}
}

type PublicationHandler struct {
	listCandidates ListPublishCandidatesFunc
}

func NewPublicationHandler(listCandidates ListPublishCandidatesFunc) *PublicationHandler {
	return &PublicationHandler{listCandidates: listCandidates}
}

// 種類の順、同じ種類の中は名前の順。入力の誤りは input.Errors（まとめて返す）
func (q *PublicationHandler) Candidates(ctx context.Context, filter PublishCandidateFilter) ([]PublishCandidate, error) {
	invalid := input.Errors{}
	nameContains, nameErr := normalizeNameContains(filter.NameContains, maxPublishCandidateNameLength)
	if nameErr != nil {
		invalid = append(invalid, nameErr)
	}
	if filter.Kinds != nil && len(filter.Kinds) == 0 {
		invalid = append(invalid, &input.Required{Field: "filter.kinds"})
	}
	if filter.Publications != nil && len(filter.Publications) == 0 {
		invalid = append(invalid, &input.Required{Field: "filter.publications"})
	}
	if len(invalid) > 0 {
		return nil, invalid
	}
	publications := filter.Publications
	if publications == nil {
		publications = defaultPublishCandidatePublications()
	}
	return q.listCandidates(ctx, ListPublishCandidatesCondition{
		NameContains: nameContains, Kinds: filter.Kinds, Publications: publications,
	})
}
