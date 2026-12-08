package readmodel

import (
	"time"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/studiorules"
)

// studio_rules の 1 行。NormalizedName は名前で引くための列、Metadata は表示用
type StudioRules struct {
	StudioRulesID  uuid.UUID
	NormalizedName string
	RegisteredAt   time.Time
	UpdatedAt      time.Time
	Metadata       StudioRulesMetadata
}

// 登録・更新した人を持たない理由は GameRulesMetadata と同じ
type StudioRulesMetadata struct {
	RegisteredAt time.Time                 `json:"registered_at"`
	UpdatedAt    time.Time                 `json:"updated_at"`
	Name         string                    `json:"name"`
	Rules        StudioRulesValuesMetadata `json:"rules"`
}

// ドメインの値の型にタグを付けない決まりのため、写した型を持つ
type StudioRulesValuesMetadata struct {
	Board StudioRulesBoardMetadata `json:"board"`
}

type StudioRulesBoardMetadata struct {
	MinSize int `json:"min_size"`
	MaxSize int `json:"max_size"`
}

// ルールのイベントだけを扱い、ほかは状態をそのまま返す。登録は空の状態に当てて行を作る
func (state StudioRules) Evolve(event domain.Event) StudioRules {
	occurredAt := event.GetMeta().OccurredAt
	switch e := event.(type) {
	case *studiorules.StudioRulesRegisteredEvent:
		state.StudioRulesID = e.PublicID
		state.RegisteredAt = occurredAt
		state.UpdatedAt = occurredAt
		state.Metadata = StudioRulesMetadata{
			RegisteredAt: occurredAt,
			UpdatedAt:    occurredAt,
			Rules: StudioRulesValuesMetadata{Board: StudioRulesBoardMetadata{
				MinSize: e.Rules.Board.MinSize.Int(),
				MaxSize: e.Rules.Board.MaxSize.Int(),
			}},
		}
	case *studiorules.StudioRulesNameRegisteredEvent:
		state.NormalizedName = domain.NormalizeName(e.Name.String())
		state.Metadata.Name = e.Name.String()
		state.UpdatedAt = occurredAt
		state.Metadata.UpdatedAt = occurredAt
	}
	return state
}
