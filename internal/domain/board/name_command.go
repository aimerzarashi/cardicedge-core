package board

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

type BoardNameRegisterCommand struct {
	BoardID ID
	Name    Name
}

type BoardNameChangeCommand struct {
	BoardID             ID
	Name                Name
	ChangedByOperatorID operator.ID
}
