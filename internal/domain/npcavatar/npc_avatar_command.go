package npcavatar

import (
	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 対象の ID は状態（初期状態・読んだ状態）が持つので、コマンドには持たせない

// 名前は名簿のコマンドで載せる。使うデッキ・思考パターンは空で始まる
type NPCAvatarRegisterCommand struct {
	PublicID               uuid.UUID
	RegisteredByOperatorID operator.ID
}

// 入力は「この一覧にする」で、外す・割り当てるの差分は Decide が作る（画面が一覧を持って送るため）。
// 割り当てるデッキが公開中かは application 層が相手のライフサイクルを読んで確かめる（相手の境界を読むのは application 層の役目のため。core#226 の決定 G）
type NPCAvatarSetDecksCommand struct {
	NPCDeckIDs          []npcdeck.ID
	ChangedByOperatorID operator.ID
}

// 思考パターンの割り当て。NPCAvatarSetDecksCommand と同じ形
type NPCAvatarSetMindsetsCommand struct {
	NPCMindsetIDs       []npcmindset.ID
	ChangedByOperatorID operator.ID
}

type NPCAvatarPublishCommand struct {
	PublishedByOperatorID operator.ID
}

type NPCAvatarRetireCommand struct {
	RetiredByOperatorID operator.ID
}

type NPCAvatarDeleteCommand struct {
	DeletedByOperatorID operator.ID
}
