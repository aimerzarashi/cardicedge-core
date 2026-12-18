package card

import (
	"time"

	"github.com/google/uuid"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/effect"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 登録はカードと名前を 1 つの事実として決める（登録のイベントと名前の登録のイベントを 1 回で保存する）。
// ID は識別子を発行してから決まるので、登録は ID を発行した後にコマンドを作る
type RegisterCreatureCommand struct {
	CardID                 ID
	PublicID               uuid.UUID
	Name                   Name
	RegisteredByOperatorID operator.ID
}

func (c RegisterCreatureCommand) RevisionTags() []domain.Tag {
	return registrationRevisionTags(c.CardID)
}

func (c RegisterCreatureCommand) ReferenceTags() []domain.Tag {
	return []domain.Tag{NameTag(c.Name)}
}

// 登録の State。3 つの種類で判断は同じだが、コマンドごとに分ける
type RegisterCreatureState struct {
	Lifecycle Lifecycle
	// 名前をほかのカードが使っている
	NameUsed bool
}

func (c RegisterCreatureCommand) Evolve(events []domain.RecordedEvent) (RegisterCreatureState, error) {
	lifecycle, err := EvolveLifecycle(c.CardID, events)
	if err != nil {
		return RegisterCreatureState{}, err
	}
	roster, rosterErr := evolveNameRoster(c.CardID, c.Name, events)
	return RegisterCreatureState{Lifecycle: lifecycle, NameUsed: roster.used}, rosterErr
}

// 登録は、カードの登録と名前の登録の 2 つのイベントを返す（1 つの事実なので 1 つの Decide にする）。
// 名簿は種類をまたいで 1 つなので、クリーチャーが使う名前はアイテム・スペルにも使えない
func (c RegisterCreatureCommand) Decide(state RegisterCreatureState, now time.Time) ([]domain.Event, error) {
	if err := checkRegistration(state.Lifecycle, state.NameUsed); err != nil {
		return nil, err
	}
	event := &CreatureRegisteredEvent{
		EventMeta:              domain.NewEventMeta(now),
		CardID:                 c.CardID,
		PublicID:               c.PublicID,
		Cost:                   DefaultCost,
		Rarity:                 DefaultRarity,
		Elements:               DefaultCreatureElements(),
		Attack:                 DefaultAttack,
		HitPoints:              DefaultHitPoints,
		ItemRestrictions:       DefaultItemRestrictions(),
		PlacementRestrictions:  DefaultPlacementRestrictions(),
		Effects:                effect.DefaultEffects(),
		RegisteredByOperatorID: c.RegisteredByOperatorID,
	}
	return []domain.Event{event, nameRegistered(c.CardID, c.Name, now)}, nil
}
