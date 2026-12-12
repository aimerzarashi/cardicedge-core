package studiorule

import (
	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 対象の ID は状態（初期状態）が持つので、コマンドには持たせない。入力は名前だけで、名前は名簿のコマンドが持つ
// （spec は既定の値で始め、変更のコマンドで入れる。2026-12-12 オーナー。core#223）
type StudioRuleRegisterCommand struct {
	PublicID uuid.UUID
}

// 変えた後のボードの spec の全体
type StudioRuleChangeBoardSpecCommand struct {
	Spec                BoardSpec
	ChangedByOperatorID operator.ID
}
