package starterset

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

type StarterSetNameRegisterCommand struct {
	StarterSetID ID
	Name         Name
}

type StarterSetNameChangeCommand struct {
	StarterSetID        ID
	Name                Name
	ChangedByOperatorID operator.ID
}
