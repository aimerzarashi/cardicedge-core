package gamerule

import (
	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 対象の ID は状態（初期状態）が持つので、コマンドには持たせない。入力は名前だけで、名前は名簿のコマンドが持つ
// （spec は既定の値で始め、変更のコマンドで入れる。2026-12-12 オーナー。core#223）
type GameRuleRegisterCommand struct {
	PublicID uuid.UUID
}

// 変えた後のプレイヤーの spec の全体
type GameRuleChangePlayerSpecCommand struct {
	Spec                PlayerSpec
	ChangedByOperatorID operator.ID
}

// 変えた後の対戦の spec の全体（NewMatchSpec で確かめたもの）
type GameRuleChangeMatchSpecCommand struct {
	Spec                MatchSpec
	ChangedByOperatorID operator.ID
}
