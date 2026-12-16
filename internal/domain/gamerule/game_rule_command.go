package gamerule

import (
	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 対象の ID はコマンドが持つ（State は判断に要る値だけを持ち、ID を持たない。core#228）

// 登録はルールと名前を 1 つの事実として決める（登録のイベントと名前の登録のイベントを 1 回で保存する）。
// 入力は名前だけで、spec は既定の値で始め、変更のコマンドで入れる（2026-12-12 オーナー。core#223）
type GameRuleRegisterCommand struct {
	GameRuleID ID
	PublicID   uuid.UUID
	Name       Name
}

// 変えた後のプレイヤーの spec の全体
type GameRuleChangePlayerSpecCommand struct {
	GameRuleID          ID
	Spec                PlayerSpec
	ChangedByOperatorID operator.ID
}

// 変えた後の対戦の spec の全体（NewMatchSpec で確かめたもの）
type GameRuleChangeMatchSpecCommand struct {
	GameRuleID          ID
	Spec                MatchSpec
	ChangedByOperatorID operator.ID
}
