package npcdeck

import (
	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/gamerule"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 対象の ID はコマンドが持つ（State は判断に要る値だけを持ち、ID を持たない。core#228）

// 登録は NPC のデッキと名前を 1 つの事実として決める（登録のイベントと名前の登録のイベントを 1 回で保存する）
type NPCDeckRegisterCommand struct {
	NPCDeckID              ID
	PublicID               uuid.UUID
	Name                   Name
	RegisteredByOperatorID operator.ID
}

// 入力は「その枚数にする」で、イベントの差分は Decide が計算する。外す（0 にする）カードを分けるのは、0 は枚数ではなく
// 操作の入力の概念のため。ルールは、ドメインが既定の値を読まず、コマンドを動かす側が game_rules を読んで渡す
type NPCDeckSetCardCountsCommand struct {
	NPCDeckID           ID
	Set                 map[card.ID]card.DeckQuantity
	Remove              []card.ID
	MatchSpec           gamerule.MatchSpec
	ChangedByOperatorID operator.ID
}

type NPCDeckPublishCommand struct {
	NPCDeckID             ID
	PublishedByOperatorID operator.ID
}

type NPCDeckRetireCommand struct {
	NPCDeckID           ID
	RetiredByOperatorID operator.ID
}

type NPCDeckDeleteCommand struct {
	NPCDeckID           ID
	DeletedByOperatorID operator.ID
}
