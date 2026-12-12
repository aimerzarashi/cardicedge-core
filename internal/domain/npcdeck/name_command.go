package npcdeck

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

type NPCDeckNameRegisterCommand struct {
	NPCDeckID ID
	Name      Name
}

type NPCDeckNameChangeCommand struct {
	NPCDeckID           ID
	Name                Name
	ChangedByOperatorID operator.ID
}
