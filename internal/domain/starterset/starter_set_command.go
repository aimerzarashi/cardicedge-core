package starterset

import (
	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 3 つの割り当ては空で始まる。名前は登録のイベントと一緒に名簿へ載せる
type StarterSetRegisterCommand struct {
	StarterSetID           ID
	PublicID               uuid.UUID
	Name                   Name
	RegisteredByOperatorID operator.ID
}

// 入力は「この一覧にする」で、外す・割り当てるの差分は Decide が作る（画面が一覧を持って送るため）。
// 新しく割り当てるものが公開中かは Decide が、境界が読んだ相手のライフサイクルの状態で確かめる
type StarterSetSetGrantDecksCommand struct {
	StarterSetID        ID
	GrantDeckIDs        []grantdeck.ID
	ChangedByOperatorID operator.ID
}

// 解放するボードの割り当て。StarterSetSetGrantDecksCommand と同じ形
type StarterSetSetUnlockBoardsCommand struct {
	StarterSetID        ID
	BoardIDs            []board.ID
	ChangedByOperatorID operator.ID
}

// 解放する NPC のアバターの割り当て。StarterSetSetGrantDecksCommand と同じ形
type StarterSetSetUnlockNPCAvatarsCommand struct {
	StarterSetID        ID
	NPCAvatarIDs        []npcavatar.ID
	ChangedByOperatorID operator.ID
}

type StarterSetPublishCommand struct {
	StarterSetID          ID
	PublishedByOperatorID operator.ID
}

type StarterSetRetireCommand struct {
	StarterSetID        ID
	RetiredByOperatorID operator.ID
}

type StarterSetDeleteCommand struct {
	StarterSetID        ID
	DeletedByOperatorID operator.ID
}
