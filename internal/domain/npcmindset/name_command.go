package npcmindset

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

type NPCMindsetRenameCommand struct {
	NPCMindsetID        ID
	Name                Name
	ChangedByOperatorID operator.ID
}
