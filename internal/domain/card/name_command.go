package card

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

type CardNameRegisterCommand struct {
	CardID ID
	Name   Name
}

type CardNameChangeCommand struct {
	CardID              ID
	Name                Name
	ChangedByOperatorID operator.ID
}
