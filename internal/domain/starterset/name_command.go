package starterset

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

type StarterSetRenameCommand struct {
	StarterSetID        ID
	Name                Name
	ChangedByOperatorID operator.ID
}
