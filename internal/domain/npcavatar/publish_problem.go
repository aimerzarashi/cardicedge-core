package npcavatar

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
)

// 使用可で公開できない理由
type PublishProblem interface {
	isPublishProblem()
}

// 使うデッキが 1 つも無い
type NPCDeckMissing struct{}

type NPCDecksUnavailable struct {
	NPCDeckIDs []npcdeck.ID
}

type NPCDecksUnpublished struct {
	NPCDeckIDs []npcdeck.ID
}

// 使う思考パターンが 1 つも無い
type NPCMindsetMissing struct{}

type NPCMindsetsUnavailable struct {
	NPCMindsetIDs []npcmindset.ID
}

type NPCMindsetsUnpublished struct {
	NPCMindsetIDs []npcmindset.ID
}

func (NPCDeckMissing) isPublishProblem()         {}
func (NPCDecksUnavailable) isPublishProblem()    {}
func (NPCDecksUnpublished) isPublishProblem()    {}
func (NPCMindsetMissing) isPublishProblem()      {}
func (NPCMindsetsUnavailable) isPublishProblem() {}
func (NPCMindsetsUnpublished) isPublishProblem() {}
