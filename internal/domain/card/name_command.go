package card

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

type CardRenameCommand struct {
	CardID              ID
	Name                Name
	ChangedByOperatorID operator.ID
}
