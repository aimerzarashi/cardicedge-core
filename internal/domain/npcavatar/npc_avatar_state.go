package npcavatar

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
)

// コマンドごとに、判断に要る値だけを持つ State を 1 つ置く（npcdeck と同じ。core#228）。
// 版・位置は持たない。対象が無い（登録していない・削除した）ことは State で表さず、Evolve が ErrNPCAvatarNotFound を返す

type NPCAvatarRegisterState struct {
	// 発行した ID の NPC のアバターがもう登録されている（ID の使い回しで、コードの誤り）
	Registered bool
	// 名前をほかの NPC のアバターが使っている
	NameUsed bool
}

type NPCAvatarSetDecksState struct {
	// 今割り当てているデッキ（割り当てた順）
	NPCDeckIDs []npcdeck.ID
	// 割り当てるデッキのライフサイクルの状態（読むタグで読む）。登録していない・削除したデッキは入らない
	NPCDeckStatuses map[npcdeck.ID]npcdeck.Status
}

type NPCAvatarSetMindsetsState struct {
	// 今割り当てている思考パターン（割り当てた順）
	NPCMindsetIDs []npcmindset.ID
	// 割り当てる思考パターンのライフサイクルの状態（読むタグで読む）。登録していない・削除した思考パターンは入らない
	NPCMindsetStatuses map[npcmindset.ID]npcmindset.Status
}

type NPCAvatarPublishState struct {
	Status Status
}

type NPCAvatarRetireState struct {
	Status Status
}

// 削除は準備中かを見て、今の名前を手放す
type NPCAvatarDeleteState struct {
	Status Status
	Name   Name
}
