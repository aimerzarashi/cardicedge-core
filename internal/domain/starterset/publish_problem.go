package starterset

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck"
)

// 使用可で公開できない理由
type PublishProblem interface {
	isPublishProblem()
}

// 解放するプリセットデッキが 1 つも無い
type PresetDeckMissing struct{}

type PresetDecksUnavailable struct {
	PresetDeckIDs []presetdeck.ID
}

type PresetDecksUnpublished struct {
	PresetDeckIDs []presetdeck.ID
}

type BoardsUnavailable struct {
	BoardIDs []board.ID
}

type BoardsUnpublished struct {
	BoardIDs []board.ID
}

type NPCAvatarsUnavailable struct {
	NPCAvatarIDs []npcavatar.ID
}

type NPCAvatarsUnpublished struct {
	NPCAvatarIDs []npcavatar.ID
}

func (PresetDeckMissing) isPublishProblem()      {}
func (PresetDecksUnavailable) isPublishProblem() {}
func (PresetDecksUnpublished) isPublishProblem() {}
func (BoardsUnavailable) isPublishProblem()      {}
func (BoardsUnpublished) isPublishProblem()      {}
func (NPCAvatarsUnavailable) isPublishProblem()  {}
func (NPCAvatarsUnpublished) isPublishProblem()  {}
