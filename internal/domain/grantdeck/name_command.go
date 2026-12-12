package grantdeck

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

type GrantDeckNameRegisterCommand struct {
	GrantDeckID ID
	Name        Name
}

type GrantDeckNameChangeCommand struct {
	GrantDeckID         ID
	Name                Name
	ChangedByOperatorID operator.ID
}
