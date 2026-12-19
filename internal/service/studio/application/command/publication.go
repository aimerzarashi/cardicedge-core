package command

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/input"
)

// まとめて公開する。1 件ずつの確かめと保存は、それぞれのマスタのハンドラーの Publish が持つ
type PublicationHandler struct {
	cards       *CardHandler
	presetDecks *PresetDeckHandler
	npcDecks    *NPCDeckHandler
	boards      *BoardHandler
	npcMindsets *NPCMindsetHandler
	npcAvatars  *NPCAvatarHandler
	starterSets *StarterSetHandler
}

func NewPublicationHandler(
	cards *CardHandler,
	presetDecks *PresetDeckHandler,
	npcDecks *NPCDeckHandler,
	boards *BoardHandler,
	npcMindsets *NPCMindsetHandler,
	npcAvatars *NPCAvatarHandler,
	starterSets *StarterSetHandler,
) *PublicationHandler {
	return &PublicationHandler{
		cards: cards, presetDecks: presetDecks, npcDecks: npcDecks, boards: boards,
		npcMindsets: npcMindsets, npcAvatars: npcAvatars, starterSets: starterSets,
	}
}

type PublishRequest struct {
	Kind MasterKind
	ID   uuid.UUID
	// 画面が一覧で見た revision
	Revision int64
}

type PublishResult struct {
	Kind    MasterKind
	ID      uuid.UUID
	Outcome PublishOutcome
}

type PublishOutcome interface {
	isPublishOutcome()
}

type Published struct {
	Revision int64
}

type PublishRefused struct {
	Problems []PublishProblem
}

// 画面が一覧を読んだ後に、ほかの操作で中身が変わっていた
type PublishConflicted struct{}

// 無い、または一覧を読んだ後に削除された
type PublishTargetNotFound struct{}

func (Published) isPublishOutcome()             {}
func (PublishRefused) isPublishOutcome()        {}
func (PublishConflicted) isPublishOutcome()     {}
func (PublishTargetNotFound) isPublishOutcome() {}

// 参照される側から先に公開する順。参照する側は、参照先が公開済みかを確かめるため
var publishOrder = []MasterKind{
	MasterKindCard,
	MasterKindPresetDeck,
	MasterKindNPCDeck,
	MasterKindNPCMindset,
	MasterKindBoard,
	MasterKindNPCAvatar,
	MasterKindStarterSet,
}

// 1 件ずつ成功・失敗し、断ったものがあっても残りを続ける（1 つの取引にしないのは、直すものがあるマスタのために、
// 関係の無いマスタの公開まで止めないため。core#231）。返す順は公開した順。空・同じマスタの重複は input.Errors で、どれも公開しない
func (c *PublicationHandler) Publish(ctx context.Context, requests []PublishRequest) ([]PublishResult, error) {
	if len(requests) == 0 {
		return nil, input.Errors{&input.Required{Field: "masters"}}
	}
	invalid := input.Errors{}
	seen := make(map[uuid.UUID]struct{}, len(requests))
	for i, request := range requests {
		if !slices.Contains(publishOrder, request.Kind) {
			return nil, fmt.Errorf("command: unknown master kind: %q", request.Kind)
		}
		if _, ok := seen[request.ID]; ok {
			invalid = append(invalid, &input.Duplicated{Field: fmt.Sprintf("masters.%d.id", i)})
		}
		seen[request.ID] = struct{}{}
	}
	if len(invalid) > 0 {
		return nil, invalid
	}
	ordered := slices.Clone(requests)
	slices.SortStableFunc(ordered, func(a, b PublishRequest) int {
		return slices.Index(publishOrder, a.Kind) - slices.Index(publishOrder, b.Kind)
	})
	results := make([]PublishResult, 0, len(ordered))
	for _, request := range ordered {
		revision, err := c.publishOne(ctx, request)
		outcome, unexpected := publishOutcome(revision, err)
		if unexpected != nil {
			return nil, unexpected
		}
		results = append(results, PublishResult{Kind: request.Kind, ID: request.ID, Outcome: outcome})
	}
	return results, nil
}

func (c *PublicationHandler) publishOne(ctx context.Context, request PublishRequest) (int64, error) {
	switch request.Kind {
	case MasterKindCard:
		changed, err := c.cards.Publish(ctx, request.ID, request.Revision)
		return changed.Revision, err
	case MasterKindPresetDeck:
		changed, err := c.presetDecks.Publish(ctx, request.ID, request.Revision)
		return changed.Revision, err
	case MasterKindNPCDeck:
		changed, err := c.npcDecks.Publish(ctx, request.ID, request.Revision)
		return changed.Revision, err
	case MasterKindBoard:
		changed, err := c.boards.Publish(ctx, request.ID, request.Revision)
		return changed.Revision, err
	case MasterKindNPCMindset:
		changed, err := c.npcMindsets.Publish(ctx, request.ID, request.Revision)
		return changed.Revision, err
	case MasterKindNPCAvatar:
		changed, err := c.npcAvatars.Publish(ctx, request.ID, request.Revision)
		return changed.Revision, err
	case MasterKindStarterSet:
		changed, err := c.starterSets.Publish(ctx, request.ID, request.Revision)
		return changed.Revision, err
	default:
		return 0, fmt.Errorf("command: unknown master kind: %q", request.Kind)
	}
}

// 1 件ごとの断りでないもの（DB の誤り・認可）は、そのまま返す
func publishOutcome(revision int64, err error) (PublishOutcome, error) {
	if err == nil {
		return Published{Revision: revision}, nil
	}
	if refused, ok := errors.AsType[*NotPublishableError](err); ok {
		return PublishRefused{Problems: refused.Problems}, nil
	}
	if errors.Is(err, ErrRevisionConflict) {
		return PublishConflicted{}, nil
	}
	for _, notFound := range []error{
		ErrCardNotFound,
		ErrPresetDeckNotFound, ErrPresetDeckDeleted,
		ErrNPCDeckNotFound, ErrNPCDeckDeleted,
		ErrBoardNotFound, ErrBoardDeleted,
		ErrNPCMindsetNotFound, ErrNPCMindsetDeleted,
		ErrNPCAvatarNotFound, ErrNPCAvatarDeleted,
		ErrStarterSetNotFound, ErrStarterSetDeleted,
	} {
		if errors.Is(err, notFound) {
			return PublishTargetNotFound{}, nil
		}
	}
	return nil, err
}
