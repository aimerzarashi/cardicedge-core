package card

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
)

// ライフサイクルの状態。ほかのリソースの Evolve も、カードがあるかを読むのに使う（プリセットデッキに新しく入れるカード等）。
// 保存済みのイベントを信じて当てるだけで、並び（二重の登録）は確かめない（壊れたイベントを出させないのは Decide。
// 2026-12-17 オーナー）。エラーにするのは、ライフサイクルのタグに来るはずのない種類のイベント（コードの誤り）だけ
func EvolveLifecycle(cardID ID, events []domain.RecordedEvent) (Lifecycle, error) {
	var lifecycle Lifecycle = Unregistered{}
	tag := LifecycleTag(cardID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		switch recorded.Event.(type) {
		case *CreatureRegisteredEvent, *ItemRegisteredEvent, *SpellRegisteredEvent:
			lifecycle = Registered{}
		default:
			return nil, ErrInvalidCardState
		}
	}
	return lifecycle, nil
}

// 使用可否。登録していなければ使用不可（有るかはライフサイクルで見る）。参照する側の判断も読む
func EvolveAvailability(cardID ID, events []domain.RecordedEvent) (master.Availability, error) {
	availability := master.AvailabilityUnavailable
	tag := AvailabilityTag(cardID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *CreatureRegisteredEvent, *ItemRegisteredEvent, *SpellRegisteredEvent:
			availability = master.AvailabilityAvailable
		case *AvailabilityChangedEvent:
			availability = e.Availability
		default:
			return "", ErrInvalidCardState
		}
	}
	return availability, nil
}

// 公開したことがあるか。参照する側の判断も読む
func EvolvePublished(cardID ID, events []domain.RecordedEvent) (bool, error) {
	published := false
	tag := PublicationTag(cardID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		switch recorded.Event.(type) {
		case *CreaturePublishedEvent, *ItemPublishedEvent, *SpellPublishedEvent:
			published = true
		default:
			return false, ErrInvalidCardState
		}
	}
	return published, nil
}

// 参照する側の公開が読むタグ（EvolvePublishReference が使う）
func PublishReferenceTags(cardID ID) []domain.Tag {
	return []domain.Tag{LifecycleTag(cardID), AvailabilityTag(cardID), PublicationTag(cardID)}
}

func EvolvePublishReference(cardID ID, events []domain.RecordedEvent) (master.PublishReference, error) {
	lifecycle, err := EvolveLifecycle(cardID, events)
	if err != nil {
		return master.PublishReference{}, err
	}
	availability, availabilityErr := EvolveAvailability(cardID, events)
	if availabilityErr != nil {
		return master.PublishReference{}, availabilityErr
	}
	published, publishedErr := EvolvePublished(cardID, events)
	_, registered := lifecycle.(Registered)
	return master.PublishReference{
		Available: registered && availability == master.AvailabilityAvailable,
		Published: published,
	}, publishedErr
}

// 今の性能（3 種類に共通の値と、種類ごとの性能）
type currentSpec struct {
	cost   Cost
	rarity Rarity
	spec   Spec
}

// 今の性能がクリーチャーでなければ ok が false（種類だけの変更を、違う種類のカードに出させないため）
func evolveCreature(cardID ID, events []domain.RecordedEvent) (CreatureSpec, bool, error) {
	current, err := evolveSpec(cardID, events)
	if err != nil {
		return CreatureSpec{}, false, err
	}
	spec, ok := current.spec.(CreatureSpec)
	return spec, ok, nil
}

func evolveItem(cardID ID, events []domain.RecordedEvent) (ItemSpec, bool, error) {
	current, err := evolveSpec(cardID, events)
	if err != nil {
		return ItemSpec{}, false, err
	}
	spec, ok := current.spec.(ItemSpec)
	return spec, ok, nil
}

func evolveSpell(cardID ID, events []domain.RecordedEvent) (SpellSpec, bool, error) {
	current, err := evolveSpec(cardID, events)
	if err != nil {
		return SpellSpec{}, false, err
	}
	spec, ok := current.spec.(SpellSpec)
	return spec, ok, nil
}

// 性能のタグを持つイベントを順に当てる。登録されていなければゼロの値（有るかはライフサイクルで見る）。
// 種類だけの変更が違う種類のカードに付いていても確かめない（出させないのは Decide）
func evolveSpec(cardID ID, events []domain.RecordedEvent) (currentSpec, error) {
	tag := SpecTag(cardID)
	var current currentSpec
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		if registered, ok := registeredSpec(recorded.Event); ok {
			current = registered
			continue
		}
		next, err := changedSpec(current, recorded.Event)
		if err != nil {
			return currentSpec{}, err
		}
		current = next
	}
	return current, nil
}

func registeredSpec(event domain.Event) (currentSpec, bool) {
	switch e := event.(type) {
	case *CreatureRegisteredEvent:
		return currentSpec{cost: e.Cost, rarity: e.Rarity, spec: CreatureSpec{
			Elements:              e.Elements,
			Attack:                e.Attack,
			HitPoints:             e.HitPoints,
			ItemRestrictions:      e.ItemRestrictions,
			PlacementRestrictions: e.PlacementRestrictions,
			Effects:               e.Effects,
		}}, true
	case *ItemRegisteredEvent:
		return currentSpec{
			cost:   e.Cost,
			rarity: e.Rarity,
			spec:   ItemSpec{Category: e.Category, Effects: e.Effects},
		}, true
	case *SpellRegisteredEvent:
		return currentSpec{cost: e.Cost, rarity: e.Rarity, spec: SpellSpec{Effect: e.Effect}}, true
	default:
		return currentSpec{}, false
	}
}

func changedSpec(current currentSpec, event domain.Event) (currentSpec, error) {
	switch e := event.(type) {
	case *CostChangedEvent:
		current.cost = e.Cost
		return current, nil
	case *RarityChangedEvent:
		current.rarity = e.Rarity
		return current, nil
	case *CreatureElementsChangedEvent:
		return withCreatureSpec(current, func(spec CreatureSpec) CreatureSpec {
			spec.Elements = e.Elements
			return spec
		})
	case *CreatureStatsChangedEvent:
		return withCreatureSpec(current, func(spec CreatureSpec) CreatureSpec {
			spec.Attack = e.Attack
			spec.HitPoints = e.HitPoints
			return spec
		})
	case *CreatureRestrictionsChangedEvent:
		return withCreatureSpec(current, func(spec CreatureSpec) CreatureSpec {
			spec.ItemRestrictions = e.ItemRestrictions
			spec.PlacementRestrictions = e.PlacementRestrictions
			return spec
		})
	case *CreatureEffectsChangedEvent:
		return withCreatureSpec(current, func(spec CreatureSpec) CreatureSpec {
			spec.Effects = e.Effects
			return spec
		})
	case *ItemCategoryChangedEvent:
		return withItemSpec(current, func(spec ItemSpec) ItemSpec {
			spec.Category = e.Category
			return spec
		})
	case *ItemEffectsChangedEvent:
		return withItemSpec(current, func(spec ItemSpec) ItemSpec {
			spec.Effects = e.Effects
			return spec
		})
	case *SpellEffectChangedEvent:
		current.spec = SpellSpec{Effect: e.Effect}
		return current, nil
	default:
		return currentSpec{}, ErrInvalidCardState
	}
}

// 違う種類のカードには来ない（Decide が出させない）ので、来ても今の性能のまま
func withCreatureSpec(current currentSpec, change func(CreatureSpec) CreatureSpec) (currentSpec, error) {
	if spec, ok := current.spec.(CreatureSpec); ok {
		current.spec = change(spec)
	}
	return current, nil
}

func withItemSpec(current currentSpec, change func(ItemSpec) ItemSpec) (currentSpec, error) {
	if spec, ok := current.spec.(ItemSpec); ok {
		current.spec = change(spec)
	}
	return current, nil
}

// 登録のイベントは種類ごとに型が分かれるので、名簿に載せる持ち主と名前を取り出す部分だけを 1 か所にまとめる
func registeredNameOf(event domain.Event) (ID, Name, bool) {
	switch e := event.(type) {
	case *CreatureRegisteredEvent:
		return e.CardID, e.Name, true
	case *ItemRegisteredEvent:
		return e.CardID, e.Name, true
	case *SpellRegisteredEvent:
		return e.CardID, e.Name, true
	default:
		return 0, "", false
	}
}

// 1 枚のカードの今の名前。登録していなければ空（有るかはライフサイクルで見る）
func EvolveCurrentName(cardID ID, events []domain.RecordedEvent) (Name, error) {
	var current Name
	tag := NameOwnerTag(cardID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		if _, registeredName, ok := registeredNameOf(recorded.Event); ok {
			current = registeredName
			continue
		}
		changed, ok := recorded.Event.(*NameChangedEvent)
		if !ok {
			return "", ErrInvalidCardNameState
		}
		current = changed.Name
	}
	return current, nil
}

// 読んだイベントのうち、名簿のイベントだけを集める（複数のタグを 1 回で Load すると、ほかのリソースのイベントも並ぶため）。
// 名前の重なり・二重の登録は確かめない（出させないのは Decide）
func evolveNameRoster(cardID ID, name Name, events []domain.RecordedEvent) (nameRoster, error) {
	nameTag := NameTag(name)
	var roster nameRoster
	for _, recorded := range events {
		if !domain.HasTagOfType(recorded.Event, nameOwnerTagType) {
			continue
		}
		if ownerID, registeredName, ok := registeredNameOf(recorded.Event); ok {
			if ownerID == cardID {
				roster.current, roster.registered = registeredName, true
			}
			if NameTag(registeredName) == nameTag {
				roster.user, roster.used = ownerID, true
			}
			continue
		}
		switch e := recorded.Event.(type) {
		case *NameChangedEvent:
			if e.CardID == cardID {
				roster.current = e.Name
			}
			if NameTag(e.PreviousName) == nameTag && roster.used && roster.user == e.CardID {
				roster.used = false
			}
			if NameTag(e.Name) == nameTag {
				roster.user, roster.used = e.CardID, true
			}
		default:
			return nameRoster{}, ErrInvalidCardNameState
		}
	}
	return roster, nil
}
