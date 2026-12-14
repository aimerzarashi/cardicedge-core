package npcavatar

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

type NPCAvatarRenameCommand struct {
	NPCAvatarID         ID
	Name                Name
	ChangedByOperatorID operator.ID
}
