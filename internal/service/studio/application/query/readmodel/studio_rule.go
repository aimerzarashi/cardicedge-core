package readmodel

import (
	"time"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/studiorule"
)

// studio_rules の 1 行。NormalizedName は名前で引く・並べるための列、Metadata は表示用
type StudioRule struct {
	StudioRuleID   uuid.UUID
	NormalizedName string
	RegisteredAt   time.Time
	UpdatedAt      time.Time
	Metadata       StudioRuleMetadata
}

// 登録・更新した人を持たない理由は GameRuleMetadata と同じ
type StudioRuleMetadata struct {
	RegisteredAt time.Time `json:"registered_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	Name         string    `json:"name"`
	// 意味は GameRuleMetadata.Revision と同じ
	Revision  int64                       `json:"revision"`
	BoardSpec StudioRuleBoardSpecMetadata `json:"board_spec"`
}

// ドメインの値の型にタグを付けない決まりのため、写した型を持つ
type StudioRuleBoardSpecMetadata struct {
	MinSize int `json:"min_size"`
	MaxSize int `json:"max_size"`
}

// 当て方は GameRule.Evolve と同じ
func (state StudioRule) Evolve(position int64, event domain.Event) StudioRule {
	occurredAt := event.GetMeta().OccurredAt
	switch e := event.(type) {
	case *studiorule.StudioRuleRegisteredEvent:
		state.StudioRuleID = e.PublicID
		state.RegisteredAt = occurredAt
		state.Metadata = StudioRuleMetadata{RegisteredAt: occurredAt, BoardSpec: studioRuleBoardSpecMetadata(e.BoardSpec)}
	case *studiorule.StudioRuleNameRegisteredEvent:
		state.NormalizedName = domain.NormalizeName(e.Name.String())
		state.Metadata.Name = e.Name.String()
	case *studiorule.StudioRuleBoardSpecChangedEvent:
		state.Metadata.BoardSpec = studioRuleBoardSpecMetadata(e.BoardSpec)
	default:
		return state
	}
	state.UpdatedAt = occurredAt
	state.Metadata.UpdatedAt = occurredAt
	state.Metadata.Revision = position
	return state
}

func studioRuleBoardSpecMetadata(spec studiorule.BoardSpec) StudioRuleBoardSpecMetadata {
	return StudioRuleBoardSpecMetadata{MinSize: spec.Size.MinSize.Int(), MaxSize: spec.Size.MaxSize.Int()}
}
