package npcdeck

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

type NPCDeckRenameCommand struct {
	NPCDeckID           ID
	Name                Name
	ChangedByOperatorID operator.ID
}
