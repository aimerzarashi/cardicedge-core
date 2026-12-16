package card

import (
	"time"

	"github.com/google/uuid"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 登録の境界。書くタグは、発行した ID の性能・ライフサイクル・名前の持ち主のタグと、名前のタグ。
// ID は識別子を発行してから決まるので、登録は ID を発行した後に境界を作る
func RegisterCreatureBoundary(cardID ID, name Name) domain.Boundary[RegisterCreatureState] {
	return domain.NewBoundary(
		registrationTags(cardID, name), nil,
		func(events []domain.RecordedEvent) (RegisterCreatureState, error) {
			return EvolveRegisterCreature(cardID, name, events)
		},
	)
}

// 登録はカードと名前を 1 つの事実として決める（登録のイベントと名前の登録のイベントを 1 回で保存する）
type RegisterCreatureCommand struct {
	CardID                 ID
	PublicID               uuid.UUID
	Name                   Name
	RegisteredByOperatorID operator.ID
}

// 登録の State。3 つの種類で判断は同じだが、コマンドごとに分ける
type RegisterCreatureState struct {
	// 発行した ID のカードがもう登録されている（ID の使い回しで、コードの誤り）
	Registered bool
	// 名前をほかのカードが使っている
	NameUsed bool
}

func EvolveRegisterCreature(
	cardID ID, name Name, events []domain.RecordedEvent,
) (RegisterCreatureState, error) {
	registered, nameUsed, err := evolveRegistration(cardID, name, events)
	return RegisterCreatureState{Registered: registered, NameUsed: nameUsed}, err
}

// 登録は、カードの登録と名前の登録の 2 つのイベントを返す（1 つの事実なので 1 つの Decide にする）。
// 名簿は種類をまたいで 1 つなので、クリーチャーが使う名前はアイテム・スペルにも使えない
func DecideRegisterCreature(
	state RegisterCreatureState, cmd RegisterCreatureCommand, now time.Time,
) ([]domain.Event, error) {
	if err := checkRegistration(state.Registered, state.NameUsed); err != nil {
		return nil, err
	}
	event := &CreatureRegisteredEvent{
		EventMeta:              domain.NewEventMeta(now),
		CardID:                 cmd.CardID,
		PublicID:               cmd.PublicID,
		Cost:                   DefaultCost,
		Rarity:                 DefaultRarity,
		Elements:               DefaultCreatureElements(),
		Attack:                 DefaultAttack,
		HitPoints:              DefaultHitPoints,
		ItemRestrictions:       DefaultItemRestrictions(),
		PlacementRestrictions:  DefaultPlacementRestrictions(),
		Effects:                effect.DefaultEffects(),
		RegisteredByOperatorID: cmd.RegisteredByOperatorID,
	}
	return []domain.Event{event, nameRegistered(cmd.CardID, cmd.Name, now)}, nil
}
