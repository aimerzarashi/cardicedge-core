package starterset

import (
	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 対象の ID は状態（初期状態・読んだ状態）が持つので、コマンドには持たせない

// 名前は名簿のコマンドで載せる。3 つの割り当ては空で始まる
type StarterSetRegisterCommand struct {
	PublicID               uuid.UUID
	RegisteredByOperatorID operator.ID
}

// 入力は「この一覧にする」で、外す・割り当てるの差分は Decide が作る（画面が一覧を持って送るため）。
// 割り当てるものが公開中かは application 層が相手のライフサイクルを読んで確かめる（相手の境界を読むのは application 層の役目のため。core#227 の決定 G）
type StarterSetSetGrantDecksCommand struct {
	GrantDeckIDs        []grantdeck.ID
	ChangedByOperatorID operator.ID
}

// 解放するボードの割り当て。StarterSetSetGrantDecksCommand と同じ形
type StarterSetSetUnlockBoardsCommand struct {
	BoardIDs            []board.ID
	ChangedByOperatorID operator.ID
}

// 解放する NPC のアバターの割り当て。StarterSetSetGrantDecksCommand と同じ形
type StarterSetSetUnlockNPCAvatarsCommand struct {
	NPCAvatarIDs        []npcavatar.ID
	ChangedByOperatorID operator.ID
}

type StarterSetPublishCommand struct {
	PublishedByOperatorID operator.ID
}

type StarterSetRetireCommand struct {
	RetiredByOperatorID operator.ID
}

type StarterSetDeleteCommand struct {
	DeletedByOperatorID operator.ID
}
