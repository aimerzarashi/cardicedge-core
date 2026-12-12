package card

import (
	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 初期状態にイベントを順に当て、当てたイベントのタグの版と位置を持たせる。渡した状態は書き換えない。
// 性能のタグを持つイベントだけを当てる（複数のタグを 1 回で Load すると、ほかのリソースのイベントも並ぶため）
func EvolveCard(initial CardState, events []domain.RecordedEvent) (CardState, error) {
	state := initial
	versions := initial.GetVersions()
	var position int64
	if c, ok := initial.(Card); ok {
		position = c.Position
	}
	for _, recorded := range events {
		if !domain.HasTagOfType(recorded.Event, cardSpecTagType) {
			continue
		}
		next, err := evolveCard(state, recorded.Event)
		if err != nil {
			return nil, err
		}
		state = next
		versions = versions.Refresh(recorded.Tags)
		position = recorded.Position
	}
	switch s := state.(type) {
	case UnregisteredCard:
		s.Versions = versions
		return s, nil
	case Card:
		s.Versions = versions
		s.Position = position
		return s, nil
	default:
		return nil, ErrInvalidCardState
	}
}

// 種類だけのイベントが違う種類のカードに付くのは、壊れた記録なので ErrInvalidCardState にする
func evolveCard(state CardState, event domain.Event) (CardState, error) {
	switch e := event.(type) {
	case *CardCreatureRegisteredEvent:
		return registered(state, e.PublicID, e.Cost, e.Rarity, CreatureSpec{
			Elements:              e.Elements,
			Attack:                e.Attack,
			HitPoints:             e.HitPoints,
			ItemRestrictions:      e.ItemRestrictions,
			PlacementRestrictions: e.PlacementRestrictions,
			Effects:               e.Effects,
		})
	case *CardItemRegisteredEvent:
		return registered(state, e.PublicID, e.Cost, e.Rarity, ItemSpec{Category: e.Category, Effects: e.Effects})
	case *CardSpellRegisteredEvent:
		return registered(state, e.PublicID, e.Cost, e.Rarity, SpellSpec{Effect: e.Effect})
	case *CardCostChangedEvent:
		c, ok := state.(Card)
		if !ok {
			return nil, ErrInvalidCardState
		}
		c.Cost = e.Cost
		return c, nil
	case *CardRarityChangedEvent:
		c, ok := state.(Card)
		if !ok {
			return nil, ErrInvalidCardState
		}
		c.Rarity = e.Rarity
		return c, nil
	case *CardCreatureElementsChangedEvent:
		return withCreatureSpec(state, func(spec CreatureSpec) CreatureSpec {
			spec.Elements = e.Elements
			return spec
		})
	case *CardCreatureStatsChangedEvent:
		return withCreatureSpec(state, func(spec CreatureSpec) CreatureSpec {
			spec.Attack = e.Attack
			spec.HitPoints = e.HitPoints
			return spec
		})
	case *CardCreatureItemRestrictionsChangedEvent:
		return withCreatureSpec(state, func(spec CreatureSpec) CreatureSpec {
			spec.ItemRestrictions = e.ItemRestrictions
			return spec
		})
	case *CardCreaturePlacementRestrictionsChangedEvent:
		return withCreatureSpec(state, func(spec CreatureSpec) CreatureSpec {
			spec.PlacementRestrictions = e.PlacementRestrictions
			return spec
		})
	case *CardCreatureEffectsChangedEvent:
		return withCreatureSpec(state, func(spec CreatureSpec) CreatureSpec {
			spec.Effects = e.Effects
			return spec
		})
	case *CardItemCategoryChangedEvent:
		return withItemSpec(state, func(spec ItemSpec) ItemSpec {
			spec.Category = e.Category
			return spec
		})
	case *CardItemEffectsChangedEvent:
		return withItemSpec(state, func(spec ItemSpec) ItemSpec {
			spec.Effects = e.Effects
			return spec
		})
	case *CardSpellEffectChangedEvent:
		c, ok := state.(Card)
		if !ok {
			return nil, ErrInvalidCardState
		}
		if _, ok := c.Spec.(SpellSpec); !ok {
			return nil, ErrInvalidCardState
		}
		c.Spec = SpellSpec{Effect: e.Effect}
		return c, nil
	default:
		return nil, ErrInvalidCardState
	}
}

func registered(state CardState, publicID uuid.UUID, cost Cost, rarity Rarity, spec Spec) (CardState, error) {
	s, ok := state.(UnregisteredCard)
	if !ok {
		return nil, ErrInvalidCardState
	}
	return Card{ID: s.ID, PublicID: publicID, Cost: cost, Rarity: rarity, Spec: spec, Versions: s.Versions}, nil
}

// EvolveCard と同じ形で、ライフサイクルの状態のタグを持つイベントだけを当てる
func EvolveCardLifecycle(initial CardState, events []domain.RecordedEvent) (CardState, error) {
	state := initial
	versions := initial.GetVersions()
	var position int64
	if c, ok := initial.(CardLifecycle); ok {
		position = c.Position
	}
	for _, recorded := range events {
		if !domain.HasTagOfType(recorded.Event, cardLifecycleTagType) {
			continue
		}
		next, err := evolveCardLifecycle(state, recorded.Event)
		if err != nil {
			return nil, err
		}
		state = next
		versions = versions.Refresh(recorded.Tags)
		position = recorded.Position
	}
	switch s := state.(type) {
	case UnregisteredCard:
		s.Versions = versions
		return s, nil
	case CardLifecycle:
		s.Versions = versions
		s.Position = position
		return s, nil
	default:
		return nil, ErrInvalidCardState
	}
}

func evolveCardLifecycle(state CardState, event domain.Event) (CardState, error) {
	switch event.(type) {
	case *CardCreatureRegisteredEvent, *CardItemRegisteredEvent, *CardSpellRegisteredEvent:
		s, ok := state.(UnregisteredCard)
		if !ok {
			return nil, ErrInvalidCardState
		}
		return CardLifecycle{ID: s.ID, Status: StatusDraft, Versions: s.Versions}, nil
	case *CardPublishedEvent:
		c, ok := state.(CardLifecycle)
		if !ok {
			return nil, ErrInvalidCardState
		}
		status, _, err := c.Status.Publish()
		if err != nil {
			return nil, err
		}
		c.Status = status
		return c, nil
	case *CardRetiredEvent:
		c, ok := state.(CardLifecycle)
		if !ok {
			return nil, ErrInvalidCardState
		}
		status, _, err := c.Status.Retire()
		if err != nil {
			return nil, err
		}
		c.Status = status
		return c, nil
	default:
		return nil, ErrInvalidCardState
	}
}

func withCreatureSpec(state CardState, change func(CreatureSpec) CreatureSpec) (CardState, error) {
	c, ok := state.(Card)
	if !ok {
		return nil, ErrInvalidCardState
	}
	spec, ok := c.Spec.(CreatureSpec)
	if !ok {
		return nil, ErrInvalidCardState
	}
	c.Spec = change(spec)
	return c, nil
}

func withItemSpec(state CardState, change func(ItemSpec) ItemSpec) (CardState, error) {
	c, ok := state.(Card)
	if !ok {
		return nil, ErrInvalidCardState
	}
	spec, ok := c.Spec.(ItemSpec)
	if !ok {
		return nil, ErrInvalidCardState
	}
	c.Spec = change(spec)
	return c, nil
}
