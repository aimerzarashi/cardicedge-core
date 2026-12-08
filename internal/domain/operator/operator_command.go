package operator

import "github.com/google/uuid"

// 対象の ID は状態（初期状態）が持つので、コマンドには持たせない
type OperatorRegisterCommand struct {
	PublicID uuid.UUID
}
