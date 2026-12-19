package command

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck"
)

// マスタの種類。種類をまたぐ操作（まとめて公開）と、公開できない理由の参照先に使う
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

type MasterReference struct {
	Kind MasterKind
	ID   uuid.UUID
	Name string
}

var ErrNotPublishable = errors.New("command: not publishable")

// 使用可で公開するときの確かめを満たしていない
type NotPublishableError struct {
	Problems []PublishProblem
}

func (e *NotPublishableError) Error() string {
	return ErrNotPublishable.Error()
}

func (e *NotPublishableError) Unwrap() error {
	return ErrNotPublishable
}

// 公開できない理由。ドメインの理由を、参照先を公開 ID と名前にして写したもの
type PublishProblem interface {
	isPublishProblem()
}

type SpellEffectMissing struct{}

type DeckTotalCardCountMismatched struct {
	TotalCount    int
	RequiredCount int
}

type DeckCardDuplicatesExceeded struct {
	Cards    []MasterReference
	MaxCount int
}

// 1 つも割り当てていない種類
type AssignmentMissing struct {
	Kind MasterKind
}

type ReferencesUnavailable struct {
	References []MasterReference
}

type ReferencesUnpublished struct {
	References []MasterReference
}

func (SpellEffectMissing) isPublishProblem()           {}
func (DeckTotalCardCountMismatched) isPublishProblem() {}
func (DeckCardDuplicatesExceeded) isPublishProblem()   {}
func (AssignmentMissing) isPublishProblem()            {}
func (ReferencesUnavailable) isPublishProblem()        {}
func (ReferencesUnpublished) isPublishProblem()        {}
func (BoardPublishProblem) isPublishProblem()          {}

func cardReferences(
	ctx context.Context, store domain.EventStore, cards domain.Identifier[card.ID], ids []card.ID,
) ([]MasterReference, error) {
	return masterReferences(ctx, store, cards, MasterKindCard, ids, card.NameOwnerTag, card.EvolveCurrentName)
}

func presetDeckReferences(
	ctx context.Context, store domain.EventStore, presetDecks domain.Identifier[presetdeck.ID], ids []presetdeck.ID,
) ([]MasterReference, error) {
	return masterReferences(
		ctx, store, presetDecks, MasterKindPresetDeck, ids, presetdeck.NameOwnerTag, presetdeck.EvolveCurrentName,
	)
}

func npcDeckReferences(
	ctx context.Context, store domain.EventStore, npcDecks domain.Identifier[npcdeck.ID], ids []npcdeck.ID,
) ([]MasterReference, error) {
	return masterReferences(ctx, store, npcDecks, MasterKindNPCDeck, ids, npcdeck.NameOwnerTag, npcdeck.EvolveCurrentName)
}

func boardReferences(
	ctx context.Context, store domain.EventStore, boards domain.Identifier[board.ID], ids []board.ID,
) ([]MasterReference, error) {
	return masterReferences(ctx, store, boards, MasterKindBoard, ids, board.NameOwnerTag, board.EvolveCurrentName)
}

func npcMindsetReferences(
	ctx context.Context, store domain.EventStore, npcMindsets domain.Identifier[npcmindset.ID], ids []npcmindset.ID,
) ([]MasterReference, error) {
	return masterReferences(
		ctx, store, npcMindsets, MasterKindNPCMindset, ids, npcmindset.NameOwnerTag, npcmindset.EvolveCurrentName,
	)
}

func npcAvatarReferences(
	ctx context.Context, store domain.EventStore, npcAvatars domain.Identifier[npcavatar.ID], ids []npcavatar.ID,
) ([]MasterReference, error) {
	return masterReferences(
		ctx, store, npcAvatars, MasterKindNPCAvatar, ids, npcavatar.NameOwnerTag, npcavatar.EvolveCurrentName,
	)
}

// 名前を read model でなくイベントから読むのは、削除した参照先は read model に行が無く、登録した直後の参照先はまだ写っていないことが
// あるため。公開を断ったときだけ呼ぶので、公開の判断の読み（保存の衝突の条件）には名前を入れない
func masterReferences[I domain.ID, N fmt.Stringer](
	ctx context.Context,
	store domain.EventStore,
	identifier domain.Identifier[I],
	kind MasterKind,
	ids []I,
	nameOwnerTag func(I) domain.Tag,
	evolveName func(I, []domain.RecordedEvent) (N, error),
) ([]MasterReference, error) {
	tags := make([]domain.Tag, 0, len(ids))
	for _, id := range ids {
		tags = append(tags, nameOwnerTag(id))
	}
	loaded, err := store.Load(ctx, tags...)
	if err != nil {
		return nil, err
	}
	publicIDs, err := identifier.PublicIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	references := make([]MasterReference, 0, len(ids))
	for _, id := range ids {
		name, err := evolveName(id, loaded)
		if err != nil {
			return nil, err
		}
		references = append(references, MasterReference{Kind: kind, ID: publicIDs[id], Name: name.String()})
	}
	return references, nil
}
