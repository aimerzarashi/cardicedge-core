package board

import (
	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 対象の ID はコマンドが持つ（State は判断に要る値だけを持ち、ID を持たない。core#228）

// 形は四角形、大きさは DefaultSize を Rules の範囲に収めた値、マスもつながりも無い準備中になる。名前も同じ 1 つの事実として載せる。
// 範囲は、ドメインが既定の値を読まず、コマンドを動かす側が studio_rules を読んで渡す
type BoardRegisterCommand struct {
	BoardID                ID
	PublicID               uuid.UUID
	Name                   Name
	Rules                  SizeRange
	RegisteredByOperatorID operator.ID
}

// 入力は変えた後の全体で、イベントの差分は Decide が前の状態と比べて作る。
// Layout は作る時点でレイアウトの決まりと、大きさの範囲（NewWidth・NewHeight が受け取る SizeRange）を守っている
type BoardChangeLayoutCommand struct {
	BoardID             ID
	Layout              Layout
	ChangedByOperatorID operator.ID
}

// 既定のルールの全体を変える（レイアウトとは別の操作。格子とは別に見直す値で、小さなフォームで扱えるため）。
// 決まりは DefaultRules を作る時点で守っている
type BoardChangeDefaultRulesCommand struct {
	BoardID             ID
	DefaultRules        DefaultRules
	ChangedByOperatorID operator.ID
}

type BoardPublishCommand struct {
	BoardID               ID
	PublishedByOperatorID operator.ID
}

type BoardRetireCommand struct {
	BoardID             ID
	RetiredByOperatorID operator.ID
}

type BoardDeleteCommand struct {
	BoardID             ID
	DeletedByOperatorID operator.ID
}
