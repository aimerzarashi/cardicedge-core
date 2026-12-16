package operator

import "github.com/google/uuid"

// ID と公開 ID は、識別子の発行で先に取る
type OperatorRegisterCommand struct {
	OperatorID ID
	PublicID   uuid.UUID
	Email      Email
}
