package npcavatar

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

type NPCAvatarNameRegisterCommand struct {
	NPCAvatarID ID
	Name        Name
}

type NPCAvatarNameChangeCommand struct {
	NPCAvatarID         ID
	Name                Name
	ChangedByOperatorID operator.ID
}
