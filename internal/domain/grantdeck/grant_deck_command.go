package grantdeck

import (
	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/gamerule"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 対象の ID は状態（初期状態・読んだ状態）が持つので、コマンドには持たせない

type GrantDeckRegisterCommand struct {
	PublicID               uuid.UUID
	RegisteredByOperatorID operator.ID
}

// 入力は「その枚数にする」で、イベントの差分は Decide が計算する。外す（0 にする）カードを分けるのは、0 は枚数ではなく
// 操作の入力の概念のため。ルールは、ドメインが既定の値を読まず、コマンドを動かす側が game_rules を読んで渡す。
// 入れるカードのライフサイクルの状態は見ない（どのカードも入れられる。core#223）
type GrantDeckSetCardCountsCommand struct {
	Set                 map[card.ID]card.DeckQuantity
	Remove              []card.ID
	MatchSpec           gamerule.MatchSpec
	ChangedByOperatorID operator.ID
}

type GrantDeckPublishCommand struct {
	PublishedByOperatorID operator.ID
}

type GrantDeckRetireCommand struct {
	RetiredByOperatorID operator.ID
}

type GrantDeckDeleteCommand struct {
	DeletedByOperatorID operator.ID
}
