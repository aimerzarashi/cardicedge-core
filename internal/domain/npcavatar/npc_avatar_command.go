package npcavatar

import (
	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 使うデッキ・思考パターンは空で始まる。名前は登録のイベントと一緒に名簿へ載せる
type NPCAvatarRegisterCommand struct {
	NPCAvatarID            ID
	PublicID               uuid.UUID
	Name                   Name
	RegisteredByOperatorID operator.ID
}

// 入力は「この一覧にする」で、外す・割り当てるの差分は Decide が作る（画面が一覧を持って送るため）。
// 新しく割り当てるデッキが公開中かは Decide が、境界が読んだデッキのライフサイクルの状態で確かめる
type NPCAvatarSetDecksCommand struct {
	NPCAvatarID         ID
	NPCDeckIDs          []npcdeck.ID
	ChangedByOperatorID operator.ID
}

// 思考パターンの割り当て。NPCAvatarSetDecksCommand と同じ形
type NPCAvatarSetMindsetsCommand struct {
	NPCAvatarID         ID
	NPCMindsetIDs       []npcmindset.ID
	ChangedByOperatorID operator.ID
}

type NPCAvatarPublishCommand struct {
	NPCAvatarID           ID
	PublishedByOperatorID operator.ID
}

type NPCAvatarRetireCommand struct {
	NPCAvatarID         ID
	RetiredByOperatorID operator.ID
}

type NPCAvatarDeleteCommand struct {
	NPCAvatarID         ID
	DeletedByOperatorID operator.ID
}
