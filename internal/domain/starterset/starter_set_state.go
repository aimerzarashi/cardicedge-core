package starterset

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
)

// コマンドごとに、判断に要る値だけを持つ State を 1 つ置く（npcavatar と同じ。core#228）。
// 版・位置は持たない。対象が無い（登録していない・削除した）ことは State で表さず、Evolve が ErrStarterSetNotFound を返す

type StarterSetRegisterState struct {
	// 発行した ID のスターターセットがもう登録されている（ID の使い回しで、コードの誤り）
	Registered bool
	// 名前をほかのスターターセットが使っている
	NameUsed bool
}

type StarterSetSetGrantDecksState struct {
	// 今割り当てている配布デッキ（割り当てた順）
	GrantDeckIDs []grantdeck.ID
	// 割り当てる配布デッキのライフサイクルの状態（読むタグで読む）。登録していない・削除した配布デッキは入らない
	GrantDeckStatuses map[grantdeck.ID]grantdeck.Status
}

type StarterSetSetUnlockBoardsState struct {
	// 今解放するボード（割り当てた順）
	BoardIDs []board.ID
	// 割り当てるボードのライフサイクルの状態（読むタグで読む）。登録していない・削除したボードは入らない
	BoardStatuses map[board.ID]board.Status
}

type StarterSetSetUnlockNPCAvatarsState struct {
	// 今解放する NPC のアバター（割り当てた順）
	NPCAvatarIDs []npcavatar.ID
	// 割り当てる NPC のアバターのライフサイクルの状態（読むタグで読む）。登録していない・削除した NPC のアバターは入らない
	NPCAvatarStatuses map[npcavatar.ID]npcavatar.Status
}

// 公開・使用不可の State は publication_state.go

// 削除は準備中かを見て、今の名前を手放す
type StarterSetDeleteState struct {
	Status Status
	Name   Name
}
