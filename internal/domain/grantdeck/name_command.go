package grantdeck

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

type GrantDeckRenameCommand struct {
	GrantDeckID         ID
	Name                Name
	ChangedByOperatorID operator.ID
}
