package command

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/input"
)

// スペルの効果の入力・結果。種類ごとの値のどれか 1 つだけを持ち、どれも無ければ効果なし（domain の effect.SpellEffect と同じ形）
type SpellEffect struct {
	DrawCards    *SpellDrawCards
	GainMagic    *SpellGainMagic
	MultipleDice *SpellMultipleDice
	FixedDice    *SpellFixedDice
	Damage       *SpellDamage
}

type SpellDrawCards struct {
	Count int
}

type SpellGainMagic struct {
	PerLap int
}

type SpellMultipleDice struct {
	Count int
	Turns int
}

type SpellFixedDice struct {
	Value int
	Turns int
}

type SpellDamage struct {
	Amount int
}

func newSpellEffect(source SpellEffect) (effect.SpellEffect, error) {
	switch {
	case source.DrawCards != nil:
		count, err := effect.NewDrawCount(source.DrawCards.Count)
		if err != nil {
			return effect.SpellEffect{}, input.Errors{&input.TooSmall{Field: "effect.drawCards.count", Min: 1}}
		}
		return effect.NewDrawCardsSpellEffect(count), nil
	case source.GainMagic != nil:
		perLap, err := effect.NewMagicPerLap(source.GainMagic.PerLap)
		if err != nil {
			return effect.SpellEffect{}, input.Errors{&input.TooSmall{Field: "effect.gainMagic.perLap", Min: 1}}
		}
		return effect.NewGainMagicSpellEffect(perLap), nil
	case source.MultipleDice != nil:
		invalid := input.Errors{}
		count, countErr := effect.NewDiceCount(source.MultipleDice.Count)
		if countErr != nil {
			invalid = append(invalid, &input.TooSmall{Field: "effect.multipleDice.count", Min: 2})
		}
		turns, turnsErr := effect.NewEffectTurns(source.MultipleDice.Turns)
		if turnsErr != nil {
			invalid = append(invalid, &input.TooSmall{Field: "effect.multipleDice.turns", Min: 1})
		}
		if len(invalid) > 0 {
			return effect.SpellEffect{}, invalid
		}
		return effect.NewMultipleDiceSpellEffect(count, turns), nil
	case source.FixedDice != nil:
		invalid := input.Errors{}
		value, valueErr := effect.NewDiceFace(source.FixedDice.Value)
		if valueErr != nil {
			invalid = append(invalid, &input.TooSmall{Field: "effect.fixedDice.value", Min: 1})
		}
		turns, turnsErr := effect.NewEffectTurns(source.FixedDice.Turns)
		if turnsErr != nil {
			invalid = append(invalid, &input.TooSmall{Field: "effect.fixedDice.turns", Min: 1})
		}
		if len(invalid) > 0 {
			return effect.SpellEffect{}, invalid
		}
		return effect.NewFixedDiceSpellEffect(value, turns), nil
	case source.Damage != nil:
		amount, err := effect.NewDamageAmount(source.Damage.Amount)
		if err != nil {
			return effect.SpellEffect{}, input.Errors{&input.TooSmall{Field: "effect.damage.amount", Min: 1}}
		}
		return effect.NewDamageSpellEffect(amount), nil
	default:
		return effect.NoSpellEffect(), nil
	}
}

func spellEffectOf(value effect.SpellEffect) SpellEffect {
	converted := SpellEffect{}
	switch {
	case value.DrawCards != nil:
		converted.DrawCards = &SpellDrawCards{Count: value.DrawCards.Count.Int()}
	case value.GainMagic != nil:
		converted.GainMagic = &SpellGainMagic{PerLap: value.GainMagic.PerLap.Int()}
	case value.MultipleDice != nil:
		converted.MultipleDice = &SpellMultipleDice{Count: value.MultipleDice.Count.Int(), Turns: value.MultipleDice.Turns.Int()}
	case value.FixedDice != nil:
		converted.FixedDice = &SpellFixedDice{Value: value.FixedDice.Value.Int(), Turns: value.FixedDice.Turns.Int()}
	case value.Damage != nil:
		converted.Damage = &SpellDamage{Amount: value.Damage.Amount.Int()}
	}
	return converted
}
