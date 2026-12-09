// studio 用 GraphQL の入口。DCB での作り直しの途中（core#220）で、コマンド・問い合わせ・投影は Step ごとに足す
package studio

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/gamerules"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/studiorules"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domaindef"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/eventdriven"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/eventstore"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/identifier"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/idp"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/command"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/infrastructure/repository"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/presentation/graphql"
)

// JWT の検証は外の世界（発行元の JWKS）に触れるため、作ったものを受け取る（テストでは idptest の鍵で作る）
type Config struct {
	Verifier *idp.Verifier
	// Verifier が確かめる iss と同じ値。オペレーターに紐づける (iss, sub) の iss に使う
	Issuer string
}

type Studio struct {
	config           Config
	operators        *command.OperatorHandler
	operatorList     *query.OperatorHandler
	operatorIDs      domain.Identifier[operator.ID]
	gameRules        *command.GameRulesHandler
	gameRulesQuery   *query.GameRulesHandler
	gameRulesIDs     domain.Identifier[gamerules.ID]
	studioRules      *command.StudioRulesHandler
	studioRulesQuery *query.StudioRulesHandler
	studioRulesIDs   domain.Identifier[studiorules.ID]
	cards            *command.CardHandler
	cardQuery        *query.CardHandler
	cardIDs          domain.Identifier[card.ID]
}

// 購読者の id と名前。全サービスの購読者を 1 か所で見渡せるよう、一覧は internal/wiring が持って渡す
type Subscribers struct {
	Operators   eventdriven.Subscriber
	GameRules   eventdriven.Subscriber
	StudioRules eventdriven.Subscriber
	Cards       eventdriven.Subscriber
}

// registry は studio の DB で種別を合わせて照合したもの
func New(config Config, registry *domaindef.Registry) (*Studio, error) {
	store, err := eventstore.New(registry, operator.Types(), gamerules.Types(), studiorules.Types(), card.Types())
	if err != nil {
		return nil, err
	}
	// DB（timestamptz）はマイクロ秒までしか持たないため、そろえておく（そろえないと、コマンドが返す日時と、
	// 保存したイベントから作る一覧の日時が食い違う）
	now := func() time.Time {
		return time.Now().UTC().Truncate(time.Microsecond)
	}
	operatorIDs := identifier.New(registry, operator.NewID)
	operators := command.NewOperatorHandler(store, operatorIDs, now)
	operatorReader := repository.NewOperatorReader()
	operatorList := query.NewOperatorHandler(operatorReader.List, operatorReader.Get, operatorIDs.PublicID, time.Now)
	gameRulesIDs := identifier.New(registry, gamerules.NewID)
	studioRulesIDs := identifier.New(registry, studiorules.NewID)
	cardIDs := identifier.New(registry, card.NewID)
	cardReader := repository.NewCardReader()
	return &Studio{
		config:           config,
		operators:        operators,
		operatorList:     operatorList,
		operatorIDs:      operatorIDs,
		gameRules:        command.NewGameRulesHandler(store, gameRulesIDs, now),
		gameRulesQuery:   query.NewGameRulesHandler(repository.NewGameRulesReader().GetByName),
		gameRulesIDs:     gameRulesIDs,
		studioRules:      command.NewStudioRulesHandler(store, studioRulesIDs, now),
		studioRulesQuery: query.NewStudioRulesHandler(repository.NewStudioRulesReader().GetByName),
		studioRulesIDs:   studioRulesIDs,
		cards:            command.NewCardHandler(store, cardIDs, now),
		cardQuery:        query.NewCardHandler(cardReader.List, cardReader.Get),
		cardIDs:          cardIDs,
	}, nil
}

func (c *Studio) RegisterProjections(hub *eventdriven.Hub, subscribers Subscribers) error {
	operators := repository.NewOperatorWriter(c.operatorIDs)
	gameRules := repository.NewGameRulesWriter(c.gameRulesIDs)
	studioRules := repository.NewStudioRulesWriter(c.studioRulesIDs)
	cards := repository.NewCardWriter(c.cardIDs, c.operatorIDs)
	return errors.Join(
		hub.RegisterProjection(eventdriven.Projection{
			Subscriber: subscribers.Operators,
			// 単位はオペレーター。登録とアドレスの登録は同じ取引で書くので、同じ単位で id の順に当たり、登録が必ず先になる
			Subscriptions: []eventdriven.Subscription{
				eventdriven.On(func(e *operator.OperatorRegisteredEvent) eventdriven.Unit { return idUnit(e.OperatorID) }),
				eventdriven.On(func(e *operator.OperatorEmailRegisteredEvent) eventdriven.Unit { return idUnit(e.OperatorID) }),
				eventdriven.On(func(e *operator.OperatorAccountLinkedEvent) eventdriven.Unit { return idUnit(e.OperatorID) }),
			},
			Apply: func(ctx context.Context, _ int64, event domain.Event) error {
				return applyOperator(ctx, operators, event)
			},
		}),
		hub.RegisterProjection(eventdriven.Projection{
			Subscriber: subscribers.GameRules,
			// 単位はルール。登録と名前の登録は同じ取引で書くので、同じ単位で id の順に当たり、登録が必ず先になる
			Subscriptions: []eventdriven.Subscription{
				eventdriven.On(func(e *gamerules.GameRulesRegisteredEvent) eventdriven.Unit { return idUnit(e.GameRulesID) }),
				eventdriven.On(func(e *gamerules.GameRulesNameRegisteredEvent) eventdriven.Unit { return idUnit(e.GameRulesID) }),
			},
			Apply: func(ctx context.Context, _ int64, event domain.Event) error {
				return applyGameRules(ctx, gameRules, event)
			},
		}),
		hub.RegisterProjection(eventdriven.Projection{
			Subscriber: subscribers.StudioRules,
			// 単位の決め方は game_rules と同じ
			Subscriptions: []eventdriven.Subscription{
				eventdriven.On(func(e *studiorules.StudioRulesRegisteredEvent) eventdriven.Unit { return idUnit(e.StudioRulesID) }),
				eventdriven.On(func(e *studiorules.StudioRulesNameRegisteredEvent) eventdriven.Unit { return idUnit(e.StudioRulesID) }),
			},
			Apply: func(ctx context.Context, _ int64, event domain.Event) error {
				return applyStudioRules(ctx, studioRules, event)
			},
		}),
		hub.RegisterProjection(eventdriven.Projection{
			Subscriber: subscribers.Cards,
			// 単位はカード。登録と名前の登録は同じ取引で書くので、同じ単位で id の順に当たり、登録が必ず先になる
			Subscriptions: cardSubscriptions(),
			Apply: func(ctx context.Context, position int64, event domain.Event) error {
				return applyCard(ctx, cards, position, event)
			},
		}),
	)
}

func cardSubscriptions() []eventdriven.Subscription {
	return []eventdriven.Subscription{
		eventdriven.On(func(e *card.CardCreatureRegisteredEvent) eventdriven.Unit { return idUnit(e.CardID) }),
		eventdriven.On(func(e *card.CardItemRegisteredEvent) eventdriven.Unit { return idUnit(e.CardID) }),
		eventdriven.On(func(e *card.CardSpellRegisteredEvent) eventdriven.Unit { return idUnit(e.CardID) }),
		eventdriven.On(func(e *card.CardNameRegisteredEvent) eventdriven.Unit { return idUnit(e.CardID) }),
		eventdriven.On(func(e *card.CardPublishedEvent) eventdriven.Unit { return idUnit(e.CardID) }),
		eventdriven.On(func(e *card.CardRetiredEvent) eventdriven.Unit { return idUnit(e.CardID) }),
		eventdriven.On(func(e *card.CardCostChangedEvent) eventdriven.Unit { return idUnit(e.CardID) }),
		eventdriven.On(func(e *card.CardRarityChangedEvent) eventdriven.Unit { return idUnit(e.CardID) }),
		eventdriven.On(func(e *card.CardCreatureElementsChangedEvent) eventdriven.Unit { return idUnit(e.CardID) }),
		eventdriven.On(func(e *card.CardCreatureStatsChangedEvent) eventdriven.Unit { return idUnit(e.CardID) }),
		eventdriven.On(func(e *card.CardCreatureItemRestrictionsChangedEvent) eventdriven.Unit { return idUnit(e.CardID) }),
		eventdriven.On(func(e *card.CardCreaturePlacementRestrictionsChangedEvent) eventdriven.Unit { return idUnit(e.CardID) }),
		eventdriven.On(func(e *card.CardCreatureEffectsChangedEvent) eventdriven.Unit { return idUnit(e.CardID) }),
		eventdriven.On(func(e *card.CardItemCategoryChangedEvent) eventdriven.Unit { return idUnit(e.CardID) }),
		eventdriven.On(func(e *card.CardItemEffectsChangedEvent) eventdriven.Unit { return idUnit(e.CardID) }),
		eventdriven.On(func(e *card.CardSpellEffectChangedEvent) eventdriven.Unit { return idUnit(e.CardID) }),
	}
}

// 登録は空の状態から行を作り、ほかは今の行に当てる（行が無ければ repository.ErrCardNotProjected で止まり、受け箱に残る）
func applyCard(ctx context.Context, cards *repository.CardWriter, position int64, event domain.Event) error {
	switch event.(type) {
	case *card.CardCreatureRegisteredEvent, *card.CardItemRegisteredEvent, *card.CardSpellRegisteredEvent:
		return cards.Upsert(ctx, readmodel.Card{}.Evolve(position, event))
	}
	cardID, ok := cardIDOf(event)
	if !ok {
		return fmt.Errorf("studio: cards does not apply %s", event.EventType())
	}
	state, err := cards.Get(ctx, cardID)
	if err != nil {
		return err
	}
	return cards.Upsert(ctx, state.Evolve(position, event))
}

// 登録より後のカードのイベントが指すカード。イベントに共通の口を持たせないのは、payload の型をイベントごとの素の構造体に保つため
func cardIDOf(event domain.Event) (card.ID, bool) {
	switch e := event.(type) {
	case *card.CardNameRegisteredEvent:
		return e.CardID, true
	case *card.CardPublishedEvent:
		return e.CardID, true
	case *card.CardRetiredEvent:
		return e.CardID, true
	case *card.CardCostChangedEvent:
		return e.CardID, true
	case *card.CardRarityChangedEvent:
		return e.CardID, true
	case *card.CardCreatureElementsChangedEvent:
		return e.CardID, true
	case *card.CardCreatureStatsChangedEvent:
		return e.CardID, true
	case *card.CardCreatureItemRestrictionsChangedEvent:
		return e.CardID, true
	case *card.CardCreaturePlacementRestrictionsChangedEvent:
		return e.CardID, true
	case *card.CardCreatureEffectsChangedEvent:
		return e.CardID, true
	case *card.CardItemCategoryChangedEvent:
		return e.CardID, true
	case *card.CardItemEffectsChangedEvent:
		return e.CardID, true
	case *card.CardSpellEffectChangedEvent:
		return e.CardID, true
	}
	return 0, false
}

// 登録は空の状態から行を作り、ほかは今の行に当てる（行が無ければ repository.ErrOperatorNotProjected で止まり、受け箱に残る）
func applyOperator(ctx context.Context, operators *repository.OperatorWriter, event domain.Event) error {
	switch e := event.(type) {
	case *operator.OperatorRegisteredEvent:
		return operators.Upsert(ctx, readmodel.Operator{}.Evolve(e))
	case *operator.OperatorEmailRegisteredEvent:
		return evolveOperator(ctx, operators, e.OperatorID, e)
	case *operator.OperatorAccountLinkedEvent:
		return evolveOperator(ctx, operators, e.OperatorID, e)
	default:
		return fmt.Errorf("studio: operators does not apply %s", event.EventType())
	}
}

func evolveOperator(ctx context.Context, operators *repository.OperatorWriter, operatorID operator.ID, event domain.Event) error {
	state, err := operators.Get(ctx, operatorID)
	if err != nil {
		return err
	}
	return operators.Upsert(ctx, state.Evolve(event))
}

// 当て方はオペレーターと同じ（行が無ければ repository.ErrGameRulesNotProjected）
func applyGameRules(ctx context.Context, gameRules *repository.GameRulesWriter, event domain.Event) error {
	switch e := event.(type) {
	case *gamerules.GameRulesRegisteredEvent:
		return gameRules.Upsert(ctx, readmodel.GameRules{}.Evolve(e))
	case *gamerules.GameRulesNameRegisteredEvent:
		state, err := gameRules.Get(ctx, e.GameRulesID)
		if err != nil {
			return err
		}
		return gameRules.Upsert(ctx, state.Evolve(e))
	default:
		return fmt.Errorf("studio: game_rules does not apply %s", event.EventType())
	}
}

// 当て方はオペレーターと同じ（行が無ければ repository.ErrStudioRulesNotProjected）
func applyStudioRules(ctx context.Context, studioRules *repository.StudioRulesWriter, event domain.Event) error {
	switch e := event.(type) {
	case *studiorules.StudioRulesRegisteredEvent:
		return studioRules.Upsert(ctx, readmodel.StudioRules{}.Evolve(e))
	case *studiorules.StudioRulesNameRegisteredEvent:
		state, err := studioRules.Get(ctx, e.StudioRulesID)
		if err != nil {
			return err
		}
		return studioRules.Upsert(ctx, state.Evolve(e))
	default:
		return fmt.Errorf("studio: studio_rules does not apply %s", event.EventType())
	}
}

func idUnit[I domain.ID](id I) eventdriven.Unit {
	return eventdriven.NewUnit(strconv.FormatInt(id.Int64(), 10))
}

// ctx は studio の DB を載せたもの
func (c *Studio) RegisterInitialOperator(ctx context.Context, email string) error {
	registered, err := c.operators.RegisterInitial(ctx, email)
	if err != nil {
		return fmt.Errorf("failed to register initial operator: %w", err)
	}
	if registered {
		slog.InfoContext(ctx, "registered initial operator")
	}
	return nil
}

// ctx は studio の DB を載せたもの。どちらも、一度も登録していなければ既定の名前と値で登録する
func (c *Studio) RegisterInitialRules(ctx context.Context) error {
	gameRulesRegistered, err := c.gameRules.RegisterInitial(ctx)
	if err != nil {
		return fmt.Errorf("failed to register initial game rules: %w", err)
	}
	if gameRulesRegistered {
		slog.InfoContext(ctx, "registered initial game rules")
	}
	studioRulesRegistered, err := c.studioRules.RegisterInitial(ctx)
	if err != nil {
		return fmt.Errorf("failed to register initial studio rules: %w", err)
	}
	if studioRulesRegistered {
		slog.InfoContext(ctx, "registered initial studio rules")
	}
	return nil
}

func (c *Studio) Mount(mux chi.Router, db *sql.DB) {
	resolver := graphql.NewResolver(c.operatorList, c.gameRules, c.gameRulesQuery, c.studioRules, c.studioRulesQuery, c.cards, c.cardQuery)
	graphql.NewHandler(mux, resolver, db, c.config.Verifier, c.config.Issuer, c.operators)
}

// `app schema studio` が書く（入口の presentation の graphql パッケージは game と名前が重なり、cmd/app で並べて import できないため、
// サービスのパッケージから出す）
func WriteSchema(w io.Writer) {
	graphql.WriteSchema(w)
}
