package card

import "errors"

var (
	ErrInvalidCardState          = errors.New("card: invalid state")
	ErrInvalidCardNameState      = errors.New("card: invalid name state")
	ErrCardNameAlreadyRegistered = errors.New("card: name already registered")
	// 名簿に載っていないカードの名前を変えようとした
	ErrCardNotFound = errors.New("card: not found")
	// 種類だけの操作を、違う種類のカードにした
	ErrNotCreature = errors.New("card: not a creature")
	ErrNotItem     = errors.New("card: not an item")
	ErrNotSpell    = errors.New("card: not a spell")

	ErrNameEmpty     = errors.New("card: name is empty")
	ErrNameTooLong   = errors.New("card: name is too long")
	ErrStatusUnknown = errors.New("card: unknown status")
	// 準備中のカードを使用不可にしようとした
	ErrInvalidStatusTransition = errors.New("card: invalid status transition")
	ErrCostNegative            = errors.New("card: cost is negative")
	ErrRarityUnknown           = errors.New("card: unknown rarity")
	ErrItemCategoryUnknown     = errors.New("card: unknown item category")

	ErrCreatureElementsEmpty        = errors.New("card: creature elements are empty")
	ErrCreatureElementUnknown       = errors.New("card: unknown creature element")
	ErrCreatureElementsDuplicated   = errors.New("card: duplicated creature element")
	ErrCreatureElementsNeutralMixed = errors.New("card: neutral is mixed with other creature elements")
	ErrAttackNegative               = errors.New("card: attack is negative")
	ErrHitPointsTooSmall            = errors.New("card: hit points are less than 1")

	ErrItemRestrictionUnknown     = errors.New("card: unknown item restriction")
	ErrItemRestrictionsDuplicated = errors.New("card: duplicated item restriction")

	ErrPlacementRestrictionUnknown     = errors.New("card: unknown placement restriction")
	ErrPlacementRestrictionsDuplicated = errors.New("card: duplicated placement restriction")

	ErrCreatureEffectNotAllowed  = errors.New("card: effect not allowed for creatures")
	ErrCreatureEffectsConflicted = errors.New("card: strike first and strike last cannot be combined")
	// 分類で持てない効果の種類（効果を変えるとき・分類を変えるとき）
	ErrItemEffectNotAllowed = errors.New("card: effect not allowed in the item category")

	ErrQuantityNotPositive       = errors.New("card: quantity must be positive")
	ErrDeckQuantityOverMax       = errors.New("card: deck quantity exceeds the max")
	ErrDeckTotalCountNotPositive = errors.New("card: deck total count must be positive")
)
