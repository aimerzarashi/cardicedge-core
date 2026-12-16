package board

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

type BoardRenameCommand struct {
	BoardID             ID
	Name                Name
	ChangedByOperatorID operator.ID
}
