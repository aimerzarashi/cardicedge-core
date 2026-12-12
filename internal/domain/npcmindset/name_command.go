package npcmindset

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

type NPCMindsetNameRegisterCommand struct {
	NPCMindsetID ID
	Name         Name
}

type NPCMindsetNameChangeCommand struct {
	NPCMindsetID        ID
	Name                Name
	ChangedByOperatorID operator.ID
}
