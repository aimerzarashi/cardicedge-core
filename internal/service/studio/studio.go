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
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/gamerule"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/starterset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/studiorule"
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
	config          Config
	operators       *command.OperatorHandler
	operatorList    *query.OperatorHandler
	operatorIDs     domain.Identifier[operator.ID]
	gameRule        *command.GameRuleHandler
	gameRuleQuery   *query.GameRuleHandler
	gameRuleIDs     domain.Identifier[gamerule.ID]
	studioRule      *command.StudioRuleHandler
	studioRuleQuery *query.StudioRuleHandler
	studioRuleIDs   domain.Identifier[studiorule.ID]
	cards           *command.CardHandler
	cardQuery       *query.CardHandler
	cardIDs         domain.Identifier[card.ID]
	grantDecks      *command.GrantDeckHandler
	grantDeckQuery  *query.GrantDeckHandler
	grantDeckIDs    domain.Identifier[grantdeck.ID]
	npcDecks        *command.NPCDeckHandler
	npcDeckQuery    *query.NPCDeckHandler
	npcDeckIDs      domain.Identifier[npcdeck.ID]
	boards          *command.BoardHandler
	boardQuery      *query.BoardHandler
	boardIDs        domain.Identifier[board.ID]
	npcMindsets     *command.NPCMindsetHandler
	npcMindsetQuery *query.NPCMindsetHandler
	npcMindsetIDs   domain.Identifier[npcmindset.ID]
	npcAvatars      *command.NPCAvatarHandler
	npcAvatarQuery  *query.NPCAvatarHandler
	npcAvatarIDs    domain.Identifier[npcavatar.ID]
	starterSets     *command.StarterSetHandler
	starterSetQuery *query.StarterSetHandler
	starterSetIDs   domain.Identifier[starterset.ID]
}

// 購読者の id と名前。全サービスの購読者を 1 か所で見渡せるよう、一覧は internal/wiring が持って渡す
type Subscribers struct {
	Operators   eventdriven.Subscriber
	GameRule    eventdriven.Subscriber
	StudioRule  eventdriven.Subscriber
	Cards       eventdriven.Subscriber
	GrantDecks  eventdriven.Subscriber
	NPCDecks    eventdriven.Subscriber
	Boards      eventdriven.Subscriber
	NPCMindsets eventdriven.Subscriber
	NPCAvatars  eventdriven.Subscriber
	StarterSets eventdriven.Subscriber
}

// registry は studio の DB で種別を合わせて照合したもの
func New(config Config, registry *domaindef.Registry) (*Studio, error) {
	store, err := eventstore.New(registry, operator.Types(), gamerule.Types(), studiorule.Types(), card.Types(), grantdeck.Types(), npcdeck.Types(), board.Types(), npcmindset.Types(), npcavatar.Types(), starterset.Types())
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
	gameRuleIDs := identifier.New(registry, gamerule.NewID)
	studioRuleIDs := identifier.New(registry, studiorule.NewID)
	cardIDs := identifier.New(registry, card.NewID)
	cardReader := repository.NewCardReader()
	grantDeckReader := repository.NewGrantDeckReader()
	npcDeckReader := repository.NewNPCDeckReader()
	grantDeckIDs := identifier.New(registry, grantdeck.NewID)
	npcDeckIDs := identifier.New(registry, npcdeck.NewID)
	gameRule := command.NewGameRuleHandler(store, gameRuleIDs, now)
	gameRuleReader := repository.NewGameRuleReader()
	studioRuleReader := repository.NewStudioRuleReader()
	studioRule := command.NewStudioRuleHandler(store, studioRuleIDs, now)
	boardIDs := identifier.New(registry, board.NewID)
	boardReader := repository.NewBoardReader()
	npcMindsetIDs := identifier.New(registry, npcmindset.NewID)
	npcMindsetReader := repository.NewNPCMindsetReader()
	npcAvatarIDs := identifier.New(registry, npcavatar.NewID)
	npcAvatarReader := repository.NewNPCAvatarReader()
	starterSetIDs := identifier.New(registry, starterset.NewID)
	starterSetReader := repository.NewStarterSetReader()
	return &Studio{
		config:          config,
		operators:       operators,
		operatorList:    operatorList,
		operatorIDs:     operatorIDs,
		gameRule:        gameRule,
		gameRuleQuery:   query.NewGameRuleHandler(gameRuleReader.List, gameRuleReader.Get),
		gameRuleIDs:     gameRuleIDs,
		studioRule:      studioRule,
		studioRuleQuery: query.NewStudioRuleHandler(studioRuleReader.List, studioRuleReader.Get),
		studioRuleIDs:   studioRuleIDs,
		cards:           command.NewCardHandler(store, cardIDs, now),
		cardQuery:       query.NewCardHandler(cardReader.List, cardReader.Get),
		cardIDs:         cardIDs,
		grantDecks:      command.NewGrantDeckHandler(store, grantDeckIDs, cardIDs, gameRule.GetDefault, now),
		grantDeckQuery:  query.NewGrantDeckHandler(grantDeckReader.List, grantDeckReader.Get),
		grantDeckIDs:    grantDeckIDs,
		npcDecks:        command.NewNPCDeckHandler(store, npcDeckIDs, cardIDs, gameRule.GetDefault, now),
		npcDeckQuery:    query.NewNPCDeckHandler(npcDeckReader.List, npcDeckReader.Get),
		npcDeckIDs:      npcDeckIDs,
		boards:          command.NewBoardHandler(store, boardIDs, studioRule.GetDefault, now),
		boardQuery:      query.NewBoardHandler(boardReader.List, boardReader.Get, studioRule.GetDefault),
		boardIDs:        boardIDs,
		npcMindsets:     command.NewNPCMindsetHandler(store, npcMindsetIDs, now),
		npcMindsetQuery: query.NewNPCMindsetHandler(npcMindsetReader.List, npcMindsetReader.Get),
		npcMindsetIDs:   npcMindsetIDs,
		npcAvatars:      command.NewNPCAvatarHandler(store, npcAvatarIDs, npcDeckIDs, npcMindsetIDs, now),
		npcAvatarQuery:  query.NewNPCAvatarHandler(npcAvatarReader.List, npcAvatarReader.Get),
		npcAvatarIDs:    npcAvatarIDs,
		starterSets:     command.NewStarterSetHandler(store, starterSetIDs, grantDeckIDs, boardIDs, npcAvatarIDs, now),
		starterSetQuery: query.NewStarterSetHandler(starterSetReader.List, starterSetReader.Get),
		starterSetIDs:   starterSetIDs,
	}, nil
}

func (c *Studio) RegisterProjections(hub *eventdriven.Hub, subscribers Subscribers) error {
	operators := repository.NewOperatorWriter(c.operatorIDs)
	gameRule := repository.NewGameRuleWriter(c.gameRuleIDs)
	studioRule := repository.NewStudioRuleWriter(c.studioRuleIDs)
	cards := repository.NewCardWriter(c.cardIDs, c.operatorIDs)
	grantDecks := repository.NewGrantDeckWriter(c.grantDeckIDs, c.cardIDs, c.operatorIDs)
	npcDecks := repository.NewNPCDeckWriter(c.npcDeckIDs, c.cardIDs, c.operatorIDs)
	boards := repository.NewBoardWriter(c.boardIDs, c.operatorIDs)
	npcMindsets := repository.NewNPCMindsetWriter(c.npcMindsetIDs, c.operatorIDs)
	npcAvatars := repository.NewNPCAvatarWriter(c.npcAvatarIDs, c.npcDeckIDs, c.npcMindsetIDs, c.operatorIDs)
	starterSets := repository.NewStarterSetWriter(c.starterSetIDs, c.grantDeckIDs, c.boardIDs, c.npcAvatarIDs, c.operatorIDs)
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
			Subscriber: subscribers.GameRule,
			// 単位はルール。登録と名前の登録は同じ取引で書くので、同じ単位で id の順に当たり、登録が必ず先になる
			Subscriptions: []eventdriven.Subscription{
				eventdriven.On(func(e *gamerule.GameRuleRegisteredEvent) eventdriven.Unit { return idUnit(e.GameRuleID) }),
				eventdriven.On(func(e *gamerule.GameRuleNameRegisteredEvent) eventdriven.Unit { return idUnit(e.GameRuleID) }),
				eventdriven.On(func(e *gamerule.GameRulePlayerSpecChangedEvent) eventdriven.Unit { return idUnit(e.GameRuleID) }),
				eventdriven.On(func(e *gamerule.GameRuleMatchSpecChangedEvent) eventdriven.Unit { return idUnit(e.GameRuleID) }),
			},
			Apply: func(ctx context.Context, position int64, event domain.Event) error {
				return applyGameRule(ctx, gameRule, position, event)
			},
		}),
		hub.RegisterProjection(eventdriven.Projection{
			Subscriber: subscribers.StudioRule,
			// 単位の決め方は game_rules と同じ
			Subscriptions: []eventdriven.Subscription{
				eventdriven.On(func(e *studiorule.StudioRuleRegisteredEvent) eventdriven.Unit { return idUnit(e.StudioRuleID) }),
				eventdriven.On(func(e *studiorule.StudioRuleNameRegisteredEvent) eventdriven.Unit { return idUnit(e.StudioRuleID) }),
				eventdriven.On(func(e *studiorule.StudioRuleBoardSpecChangedEvent) eventdriven.Unit { return idUnit(e.StudioRuleID) }),
			},
			Apply: func(ctx context.Context, position int64, event domain.Event) error {
				return applyStudioRule(ctx, studioRule, position, event)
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
		hub.RegisterProjection(eventdriven.Projection{
			Subscriber: subscribers.GrantDecks,
			// 単位はデッキ。登録と名前の登録は同じ取引で書くので、同じ単位で id の順に当たり、登録が必ず先になる
			Subscriptions: []eventdriven.Subscription{
				eventdriven.On(func(e *grantdeck.GrantDeckRegisteredEvent) eventdriven.Unit { return idUnit(e.GrantDeckID) }),
				eventdriven.On(func(e *grantdeck.GrantDeckNameRegisteredEvent) eventdriven.Unit { return idUnit(e.GrantDeckID) }),
				eventdriven.On(func(e *grantdeck.GrantDeckNameChangedEvent) eventdriven.Unit { return idUnit(e.GrantDeckID) }),
				eventdriven.On(func(e *grantdeck.GrantDeckCardCountsChangedEvent) eventdriven.Unit { return idUnit(e.GrantDeckID) }),
				eventdriven.On(func(e *grantdeck.GrantDeckPublishedEvent) eventdriven.Unit { return idUnit(e.GrantDeckID) }),
				eventdriven.On(func(e *grantdeck.GrantDeckRetiredEvent) eventdriven.Unit { return idUnit(e.GrantDeckID) }),
				eventdriven.On(func(e *grantdeck.GrantDeckDeletedEvent) eventdriven.Unit { return idUnit(e.GrantDeckID) }),
			},
			Apply: func(ctx context.Context, position int64, event domain.Event) error {
				if _, ok := event.(*grantdeck.GrantDeckRegisteredEvent); ok {
					return grantDecks.Upsert(ctx, readmodel.Deck{}.EvolveGrantDeck(position, event))
				}
				grantDeckID, ok := grantDeckIDOf(event)
				if !ok {
					return fmt.Errorf("studio: grant_decks does not apply %s", event.EventType())
				}
				return evolveDeck(ctx, grantDecks, grantDeckID, func(state readmodel.Deck) readmodel.Deck {
					return state.EvolveGrantDeck(position, event)
				})
			},
		}),
		hub.RegisterProjection(eventdriven.Projection{
			Subscriber: subscribers.NPCDecks,
			// 単位の決め方は grant_decks と同じ
			Subscriptions: []eventdriven.Subscription{
				eventdriven.On(func(e *npcdeck.NPCDeckRegisteredEvent) eventdriven.Unit { return idUnit(e.NPCDeckID) }),
				eventdriven.On(func(e *npcdeck.NPCDeckNameRegisteredEvent) eventdriven.Unit { return idUnit(e.NPCDeckID) }),
				eventdriven.On(func(e *npcdeck.NPCDeckNameChangedEvent) eventdriven.Unit { return idUnit(e.NPCDeckID) }),
				eventdriven.On(func(e *npcdeck.NPCDeckCardCountsChangedEvent) eventdriven.Unit { return idUnit(e.NPCDeckID) }),
				eventdriven.On(func(e *npcdeck.NPCDeckPublishedEvent) eventdriven.Unit { return idUnit(e.NPCDeckID) }),
				eventdriven.On(func(e *npcdeck.NPCDeckRetiredEvent) eventdriven.Unit { return idUnit(e.NPCDeckID) }),
				eventdriven.On(func(e *npcdeck.NPCDeckDeletedEvent) eventdriven.Unit { return idUnit(e.NPCDeckID) }),
			},
			Apply: func(ctx context.Context, position int64, event domain.Event) error {
				if _, ok := event.(*npcdeck.NPCDeckRegisteredEvent); ok {
					return npcDecks.Upsert(ctx, readmodel.Deck{}.EvolveNPCDeck(position, event))
				}
				npcDeckID, ok := npcDeckIDOf(event)
				if !ok {
					return fmt.Errorf("studio: npc_decks does not apply %s", event.EventType())
				}
				return evolveDeck(ctx, npcDecks, npcDeckID, func(state readmodel.Deck) readmodel.Deck {
					return state.EvolveNPCDeck(position, event)
				})
			},
		}),
		hub.RegisterProjection(eventdriven.Projection{
			Subscriber: subscribers.Boards,
			// 単位はボード。登録と名前の登録は同じ取引で書くので、同じ単位で id の順に当たり、登録が必ず先になる
			Subscriptions: []eventdriven.Subscription{
				eventdriven.On(func(e *board.BoardRegisteredEvent) eventdriven.Unit { return idUnit(e.BoardID) }),
				eventdriven.On(func(e *board.BoardNameRegisteredEvent) eventdriven.Unit { return idUnit(e.BoardID) }),
				eventdriven.On(func(e *board.BoardNameChangedEvent) eventdriven.Unit { return idUnit(e.BoardID) }),
				eventdriven.On(func(e *board.BoardLayoutChangedEvent) eventdriven.Unit { return idUnit(e.BoardID) }),
				eventdriven.On(func(e *board.BoardDefaultRulesChangedEvent) eventdriven.Unit { return idUnit(e.BoardID) }),
				eventdriven.On(func(e *board.BoardPublishedEvent) eventdriven.Unit { return idUnit(e.BoardID) }),
				eventdriven.On(func(e *board.BoardRetiredEvent) eventdriven.Unit { return idUnit(e.BoardID) }),
				eventdriven.On(func(e *board.BoardDeletedEvent) eventdriven.Unit { return idUnit(e.BoardID) }),
			},
			Apply: func(ctx context.Context, position int64, event domain.Event) error {
				return applyBoard(ctx, boards, position, event)
			},
		}),
		hub.RegisterProjection(eventdriven.Projection{
			Subscriber: subscribers.NPCMindsets,
			// 単位の決め方は boards と同じ
			Subscriptions: []eventdriven.Subscription{
				eventdriven.On(func(e *npcmindset.NPCMindsetRegisteredEvent) eventdriven.Unit { return idUnit(e.NPCMindsetID) }),
				eventdriven.On(func(e *npcmindset.NPCMindsetNameRegisteredEvent) eventdriven.Unit { return idUnit(e.NPCMindsetID) }),
				eventdriven.On(func(e *npcmindset.NPCMindsetNameChangedEvent) eventdriven.Unit { return idUnit(e.NPCMindsetID) }),
				eventdriven.On(func(e *npcmindset.NPCMindsetActionWeightsChangedEvent) eventdriven.Unit {
					return idUnit(e.NPCMindsetID)
				}),
				eventdriven.On(func(e *npcmindset.NPCMindsetCriterionWeightsChangedEvent) eventdriven.Unit {
					return idUnit(e.NPCMindsetID)
				}),
				eventdriven.On(func(e *npcmindset.NPCMindsetPublishedEvent) eventdriven.Unit { return idUnit(e.NPCMindsetID) }),
				eventdriven.On(func(e *npcmindset.NPCMindsetRetiredEvent) eventdriven.Unit { return idUnit(e.NPCMindsetID) }),
				eventdriven.On(func(e *npcmindset.NPCMindsetDeletedEvent) eventdriven.Unit { return idUnit(e.NPCMindsetID) }),
			},
			Apply: func(ctx context.Context, position int64, event domain.Event) error {
				return applyNPCMindset(ctx, npcMindsets, position, event)
			},
		}),
		hub.RegisterProjection(eventdriven.Projection{
			Subscriber: subscribers.NPCAvatars,
			// 単位の決め方は boards と同じ
			Subscriptions: []eventdriven.Subscription{
				eventdriven.On(func(e *npcavatar.NPCAvatarRegisteredEvent) eventdriven.Unit { return idUnit(e.NPCAvatarID) }),
				eventdriven.On(func(e *npcavatar.NPCAvatarNameRegisteredEvent) eventdriven.Unit { return idUnit(e.NPCAvatarID) }),
				eventdriven.On(func(e *npcavatar.NPCAvatarNameChangedEvent) eventdriven.Unit { return idUnit(e.NPCAvatarID) }),
				eventdriven.On(func(e *npcavatar.NPCAvatarDecksUnassignedEvent) eventdriven.Unit { return idUnit(e.NPCAvatarID) }),
				eventdriven.On(func(e *npcavatar.NPCAvatarDecksAssignedEvent) eventdriven.Unit { return idUnit(e.NPCAvatarID) }),
				eventdriven.On(func(e *npcavatar.NPCAvatarMindsetsUnassignedEvent) eventdriven.Unit {
					return idUnit(e.NPCAvatarID)
				}),
				eventdriven.On(func(e *npcavatar.NPCAvatarMindsetsAssignedEvent) eventdriven.Unit { return idUnit(e.NPCAvatarID) }),
				eventdriven.On(func(e *npcavatar.NPCAvatarPublishedEvent) eventdriven.Unit { return idUnit(e.NPCAvatarID) }),
				eventdriven.On(func(e *npcavatar.NPCAvatarRetiredEvent) eventdriven.Unit { return idUnit(e.NPCAvatarID) }),
				eventdriven.On(func(e *npcavatar.NPCAvatarDeletedEvent) eventdriven.Unit { return idUnit(e.NPCAvatarID) }),
			},
			Apply: func(ctx context.Context, position int64, event domain.Event) error {
				return applyNPCAvatar(ctx, npcAvatars, position, event)
			},
		}),
		hub.RegisterProjection(eventdriven.Projection{
			Subscriber: subscribers.StarterSets,
			// 単位の決め方は boards と同じ。公開・使用不可のイベントは公開の枠のタグも持つが、単位はそのイベントのセット
			Subscriptions: []eventdriven.Subscription{
				eventdriven.On(func(e *starterset.StarterSetRegisteredEvent) eventdriven.Unit { return idUnit(e.StarterSetID) }),
				eventdriven.On(func(e *starterset.StarterSetNameRegisteredEvent) eventdriven.Unit { return idUnit(e.StarterSetID) }),
				eventdriven.On(func(e *starterset.StarterSetNameChangedEvent) eventdriven.Unit { return idUnit(e.StarterSetID) }),
				eventdriven.On(func(e *starterset.StarterSetGrantDecksUnassignedEvent) eventdriven.Unit {
					return idUnit(e.StarterSetID)
				}),
				eventdriven.On(func(e *starterset.StarterSetGrantDecksAssignedEvent) eventdriven.Unit { return idUnit(e.StarterSetID) }),
				eventdriven.On(func(e *starterset.StarterSetUnlockBoardsUnassignedEvent) eventdriven.Unit {
					return idUnit(e.StarterSetID)
				}),
				eventdriven.On(func(e *starterset.StarterSetUnlockBoardsAssignedEvent) eventdriven.Unit {
					return idUnit(e.StarterSetID)
				}),
				eventdriven.On(func(e *starterset.StarterSetUnlockNPCAvatarsUnassignedEvent) eventdriven.Unit {
					return idUnit(e.StarterSetID)
				}),
				eventdriven.On(func(e *starterset.StarterSetUnlockNPCAvatarsAssignedEvent) eventdriven.Unit {
					return idUnit(e.StarterSetID)
				}),
				eventdriven.On(func(e *starterset.StarterSetPublishedEvent) eventdriven.Unit { return idUnit(e.StarterSetID) }),
				eventdriven.On(func(e *starterset.StarterSetRetiredEvent) eventdriven.Unit { return idUnit(e.StarterSetID) }),
				eventdriven.On(func(e *starterset.StarterSetDeletedEvent) eventdriven.Unit { return idUnit(e.StarterSetID) }),
			},
			Apply: func(ctx context.Context, position int64, event domain.Event) error {
				return applyStarterSet(ctx, starterSets, position, event)
			},
		}),
	)
}

// 当て方は applyBoard と同じ
func applyStarterSet(ctx context.Context, starterSets *repository.StarterSetWriter, position int64, event domain.Event) error {
	if _, ok := event.(*starterset.StarterSetRegisteredEvent); ok {
		return starterSets.Upsert(ctx, readmodel.StarterSet{}.Evolve(position, event))
	}
	starterSetID, ok := starterSetIDOf(event)
	if !ok {
		return fmt.Errorf("studio: starter_sets does not apply %s", event.EventType())
	}
	state, err := starterSets.Get(ctx, starterSetID)
	if err != nil {
		return err
	}
	next := state.Evolve(position, event)
	if next.Deleted {
		return starterSets.Delete(ctx, next)
	}
	return starterSets.Upsert(ctx, next)
}

// 登録より後のスターターセットのイベントが指すセット（共通の口を持たせない理由は cardIDOf と同じ）
func starterSetIDOf(event domain.Event) (starterset.ID, bool) {
	switch e := event.(type) {
	case *starterset.StarterSetNameRegisteredEvent:
		return e.StarterSetID, true
	case *starterset.StarterSetNameChangedEvent:
		return e.StarterSetID, true
	case *starterset.StarterSetGrantDecksUnassignedEvent:
		return e.StarterSetID, true
	case *starterset.StarterSetGrantDecksAssignedEvent:
		return e.StarterSetID, true
	case *starterset.StarterSetUnlockBoardsUnassignedEvent:
		return e.StarterSetID, true
	case *starterset.StarterSetUnlockBoardsAssignedEvent:
		return e.StarterSetID, true
	case *starterset.StarterSetUnlockNPCAvatarsUnassignedEvent:
		return e.StarterSetID, true
	case *starterset.StarterSetUnlockNPCAvatarsAssignedEvent:
		return e.StarterSetID, true
	case *starterset.StarterSetPublishedEvent:
		return e.StarterSetID, true
	case *starterset.StarterSetRetiredEvent:
		return e.StarterSetID, true
	case *starterset.StarterSetDeletedEvent:
		return e.StarterSetID, true
	}
	return 0, false
}

// 当て方は applyBoard と同じ
func applyNPCAvatar(ctx context.Context, npcAvatars *repository.NPCAvatarWriter, position int64, event domain.Event) error {
	if _, ok := event.(*npcavatar.NPCAvatarRegisteredEvent); ok {
		return npcAvatars.Upsert(ctx, readmodel.NPCAvatar{}.Evolve(position, event))
	}
	npcAvatarID, ok := npcAvatarIDOf(event)
	if !ok {
		return fmt.Errorf("studio: npc_avatars does not apply %s", event.EventType())
	}
	state, err := npcAvatars.Get(ctx, npcAvatarID)
	if err != nil {
		return err
	}
	next := state.Evolve(position, event)
	if next.Deleted {
		return npcAvatars.Delete(ctx, next)
	}
	return npcAvatars.Upsert(ctx, next)
}

// 登録より後の NPC のアバターのイベントが指すアバター（共通の口を持たせない理由は cardIDOf と同じ）
func npcAvatarIDOf(event domain.Event) (npcavatar.ID, bool) {
	switch e := event.(type) {
	case *npcavatar.NPCAvatarNameRegisteredEvent:
		return e.NPCAvatarID, true
	case *npcavatar.NPCAvatarNameChangedEvent:
		return e.NPCAvatarID, true
	case *npcavatar.NPCAvatarDecksUnassignedEvent:
		return e.NPCAvatarID, true
	case *npcavatar.NPCAvatarDecksAssignedEvent:
		return e.NPCAvatarID, true
	case *npcavatar.NPCAvatarMindsetsUnassignedEvent:
		return e.NPCAvatarID, true
	case *npcavatar.NPCAvatarMindsetsAssignedEvent:
		return e.NPCAvatarID, true
	case *npcavatar.NPCAvatarPublishedEvent:
		return e.NPCAvatarID, true
	case *npcavatar.NPCAvatarRetiredEvent:
		return e.NPCAvatarID, true
	case *npcavatar.NPCAvatarDeletedEvent:
		return e.NPCAvatarID, true
	}
	return 0, false
}

// 当て方は applyBoard と同じ
func applyNPCMindset(ctx context.Context, npcMindsets *repository.NPCMindsetWriter, position int64, event domain.Event) error {
	if _, ok := event.(*npcmindset.NPCMindsetRegisteredEvent); ok {
		return npcMindsets.Upsert(ctx, readmodel.NPCMindset{}.Evolve(position, event))
	}
	npcMindsetID, ok := npcMindsetIDOf(event)
	if !ok {
		return fmt.Errorf("studio: npc_mindsets does not apply %s", event.EventType())
	}
	state, err := npcMindsets.Get(ctx, npcMindsetID)
	if err != nil {
		return err
	}
	next := state.Evolve(position, event)
	if next.Deleted {
		return npcMindsets.Delete(ctx, next)
	}
	return npcMindsets.Upsert(ctx, next)
}

// 登録より後の思考パターンのイベントが指す思考パターン（共通の口を持たせない理由は cardIDOf と同じ）
func npcMindsetIDOf(event domain.Event) (npcmindset.ID, bool) {
	switch e := event.(type) {
	case *npcmindset.NPCMindsetNameRegisteredEvent:
		return e.NPCMindsetID, true
	case *npcmindset.NPCMindsetNameChangedEvent:
		return e.NPCMindsetID, true
	case *npcmindset.NPCMindsetActionWeightsChangedEvent:
		return e.NPCMindsetID, true
	case *npcmindset.NPCMindsetCriterionWeightsChangedEvent:
		return e.NPCMindsetID, true
	case *npcmindset.NPCMindsetPublishedEvent:
		return e.NPCMindsetID, true
	case *npcmindset.NPCMindsetRetiredEvent:
		return e.NPCMindsetID, true
	case *npcmindset.NPCMindsetDeletedEvent:
		return e.NPCMindsetID, true
	}
	return 0, false
}

// 登録は空の状態から行を作り、ほかは今の行に当てる（行が無ければ repository.ErrBoardNotProjected で止まり、受け箱に残る）。
// 削除を当てたら行を消す
func applyBoard(ctx context.Context, boards *repository.BoardWriter, position int64, event domain.Event) error {
	if _, ok := event.(*board.BoardRegisteredEvent); ok {
		return boards.Upsert(ctx, readmodel.Board{}.Evolve(position, event))
	}
	boardID, ok := boardIDOf(event)
	if !ok {
		return fmt.Errorf("studio: boards does not apply %s", event.EventType())
	}
	state, err := boards.Get(ctx, boardID)
	if err != nil {
		return err
	}
	next := state.Evolve(position, event)
	if next.Deleted {
		return boards.Delete(ctx, next)
	}
	return boards.Upsert(ctx, next)
}

// 登録より後のボードのイベントが指すボード（共通の口を持たせない理由は cardIDOf と同じ）
func boardIDOf(event domain.Event) (board.ID, bool) {
	switch e := event.(type) {
	case *board.BoardNameRegisteredEvent:
		return e.BoardID, true
	case *board.BoardNameChangedEvent:
		return e.BoardID, true
	case *board.BoardLayoutChangedEvent:
		return e.BoardID, true
	case *board.BoardDefaultRulesChangedEvent:
		return e.BoardID, true
	case *board.BoardPublishedEvent:
		return e.BoardID, true
	case *board.BoardRetiredEvent:
		return e.BoardID, true
	case *board.BoardDeletedEvent:
		return e.BoardID, true
	}
	return 0, false
}

// 今の行に当てる（行が無ければ repository.ErrDeckNotProjected で止まり、受け箱に残る）。削除を当てたら行を消す
func evolveDeck[I domain.ID](ctx context.Context, decks *repository.DeckWriter[I], deckID I, evolve func(readmodel.Deck) readmodel.Deck) error {
	state, err := decks.Get(ctx, deckID)
	if err != nil {
		return err
	}
	next := evolve(state)
	if next.Deleted {
		return decks.Delete(ctx, next)
	}
	return decks.Upsert(ctx, next)
}

// 登録より後の配布デッキのイベントが指すデッキ（共通の口を持たせない理由は cardIDOf と同じ）
func grantDeckIDOf(event domain.Event) (grantdeck.ID, bool) {
	switch e := event.(type) {
	case *grantdeck.GrantDeckNameRegisteredEvent:
		return e.GrantDeckID, true
	case *grantdeck.GrantDeckNameChangedEvent:
		return e.GrantDeckID, true
	case *grantdeck.GrantDeckCardCountsChangedEvent:
		return e.GrantDeckID, true
	case *grantdeck.GrantDeckPublishedEvent:
		return e.GrantDeckID, true
	case *grantdeck.GrantDeckRetiredEvent:
		return e.GrantDeckID, true
	case *grantdeck.GrantDeckDeletedEvent:
		return e.GrantDeckID, true
	}
	return 0, false
}

func npcDeckIDOf(event domain.Event) (npcdeck.ID, bool) {
	switch e := event.(type) {
	case *npcdeck.NPCDeckNameRegisteredEvent:
		return e.NPCDeckID, true
	case *npcdeck.NPCDeckNameChangedEvent:
		return e.NPCDeckID, true
	case *npcdeck.NPCDeckCardCountsChangedEvent:
		return e.NPCDeckID, true
	case *npcdeck.NPCDeckPublishedEvent:
		return e.NPCDeckID, true
	case *npcdeck.NPCDeckRetiredEvent:
		return e.NPCDeckID, true
	case *npcdeck.NPCDeckDeletedEvent:
		return e.NPCDeckID, true
	}
	return 0, false
}

func cardSubscriptions() []eventdriven.Subscription {
	return []eventdriven.Subscription{
		eventdriven.On(func(e *card.CardCreatureRegisteredEvent) eventdriven.Unit { return idUnit(e.CardID) }),
		eventdriven.On(func(e *card.CardItemRegisteredEvent) eventdriven.Unit { return idUnit(e.CardID) }),
		eventdriven.On(func(e *card.CardSpellRegisteredEvent) eventdriven.Unit { return idUnit(e.CardID) }),
		eventdriven.On(func(e *card.CardNameRegisteredEvent) eventdriven.Unit { return idUnit(e.CardID) }),
		eventdriven.On(func(e *card.CardNameChangedEvent) eventdriven.Unit { return idUnit(e.CardID) }),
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
	case *card.CardNameChangedEvent:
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

// 登録は空の状態から行を作り、ほかは今の行に当てる（行が無ければ repository.ErrGameRuleNotProjected）
func applyGameRule(ctx context.Context, gameRule *repository.GameRuleWriter, position int64, event domain.Event) error {
	if registered, ok := event.(*gamerule.GameRuleRegisteredEvent); ok {
		return gameRule.Upsert(ctx, readmodel.GameRule{}.Evolve(position, registered))
	}
	gameRuleID, ok := gameRuleIDOf(event)
	if !ok {
		return fmt.Errorf("studio: game_rules does not apply %s", event.EventType())
	}
	state, err := gameRule.Get(ctx, gameRuleID)
	if err != nil {
		return err
	}
	return gameRule.Upsert(ctx, state.Evolve(position, event))
}

// 当て方は applyGameRule と同じ（行が無ければ repository.ErrStudioRuleNotProjected）
func applyStudioRule(ctx context.Context, studioRule *repository.StudioRuleWriter, position int64, event domain.Event) error {
	if registered, ok := event.(*studiorule.StudioRuleRegisteredEvent); ok {
		return studioRule.Upsert(ctx, readmodel.StudioRule{}.Evolve(position, registered))
	}
	studioRuleID, ok := studioRuleIDOf(event)
	if !ok {
		return fmt.Errorf("studio: studio_rules does not apply %s", event.EventType())
	}
	state, err := studioRule.Get(ctx, studioRuleID)
	if err != nil {
		return err
	}
	return studioRule.Upsert(ctx, state.Evolve(position, event))
}

// 登録より後のルールのイベントが指すルール（共通の口を持たせない理由は cardIDOf と同じ）
func gameRuleIDOf(event domain.Event) (gamerule.ID, bool) {
	switch e := event.(type) {
	case *gamerule.GameRuleNameRegisteredEvent:
		return e.GameRuleID, true
	case *gamerule.GameRulePlayerSpecChangedEvent:
		return e.GameRuleID, true
	case *gamerule.GameRuleMatchSpecChangedEvent:
		return e.GameRuleID, true
	}
	return 0, false
}

func studioRuleIDOf(event domain.Event) (studiorule.ID, bool) {
	switch e := event.(type) {
	case *studiorule.StudioRuleNameRegisteredEvent:
		return e.StudioRuleID, true
	case *studiorule.StudioRuleBoardSpecChangedEvent:
		return e.StudioRuleID, true
	}
	return 0, false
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
	gameRuleRegistered, err := c.gameRule.RegisterInitial(ctx)
	if err != nil {
		return fmt.Errorf("failed to register initial game rules: %w", err)
	}
	if gameRuleRegistered {
		slog.InfoContext(ctx, "registered initial game rules")
	}
	studioRuleRegistered, err := c.studioRule.RegisterInitial(ctx)
	if err != nil {
		return fmt.Errorf("failed to register initial studio rules: %w", err)
	}
	if studioRuleRegistered {
		slog.InfoContext(ctx, "registered initial studio rules")
	}
	return nil
}

func (c *Studio) Mount(mux chi.Router, db *sql.DB) {
	resolver := graphql.NewResolver(c.operatorList, c.gameRule, c.gameRuleQuery, c.studioRule, c.studioRuleQuery, c.cards, c.cardQuery,
		c.grantDecks, c.grantDeckQuery, c.npcDecks, c.npcDeckQuery, c.boards, c.boardQuery, c.npcMindsets, c.npcMindsetQuery,
		c.npcAvatars, c.npcAvatarQuery, c.starterSets, c.starterSetQuery)
	graphql.NewHandler(mux, resolver, db, c.config.Verifier, c.config.Issuer, c.operators)
}

// `app schema studio` が書く（入口の presentation の graphql パッケージは game と名前が重なり、cmd/app で並べて import できないため、
// サービスのパッケージから出す）
func WriteSchema(w io.Writer) {
	graphql.WriteSchema(w)
}
