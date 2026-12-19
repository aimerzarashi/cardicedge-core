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
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck"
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
	config           Config
	operators        *command.OperatorHandler
	operatorList     *query.OperatorHandler
	operatorIDs      domain.Identifier[operator.ID]
	gameRule         *command.GameRuleHandler
	gameRuleQuery    *query.GameRuleHandler
	gameRuleIDs      domain.Identifier[gamerule.ID]
	studioRule       *command.StudioRuleHandler
	studioRuleQuery  *query.StudioRuleHandler
	studioRuleIDs    domain.Identifier[studiorule.ID]
	cards            *command.CardHandler
	cardQuery        *query.CardHandler
	cardIDs          domain.Identifier[card.ID]
	presetDecks      *command.PresetDeckHandler
	presetDeckQuery  *query.PresetDeckHandler
	presetDeckIDs    domain.Identifier[presetdeck.ID]
	npcDecks         *command.NPCDeckHandler
	npcDeckQuery     *query.NPCDeckHandler
	npcDeckIDs       domain.Identifier[npcdeck.ID]
	boards           *command.BoardHandler
	boardQuery       *query.BoardHandler
	boardIDs         domain.Identifier[board.ID]
	npcMindsets      *command.NPCMindsetHandler
	npcMindsetQuery  *query.NPCMindsetHandler
	npcMindsetIDs    domain.Identifier[npcmindset.ID]
	npcAvatars       *command.NPCAvatarHandler
	npcAvatarQuery   *query.NPCAvatarHandler
	npcAvatarIDs     domain.Identifier[npcavatar.ID]
	starterSets      *command.StarterSetHandler
	starterSetQuery  *query.StarterSetHandler
	starterSetIDs    domain.Identifier[starterset.ID]
	publications     *command.PublicationHandler
	publicationQuery *query.PublicationHandler
}

// 購読者の id と名前。全サービスの購読者を 1 か所で見渡せるよう、一覧は internal/wiring が持って渡す
type Subscribers struct {
	Operators   eventdriven.Subscriber
	GameRule    eventdriven.Subscriber
	StudioRule  eventdriven.Subscriber
	Cards       eventdriven.Subscriber
	PresetDecks eventdriven.Subscriber
	NPCDecks    eventdriven.Subscriber
	Boards      eventdriven.Subscriber
	NPCMindsets eventdriven.Subscriber
	NPCAvatars  eventdriven.Subscriber
	StarterSets eventdriven.Subscriber
}

// registry は studio の DB で種別を合わせて照合したもの
func New(config Config, registry *domaindef.Registry) (*Studio, error) {
	store, err := eventstore.New(registry, operator.Types(), gamerule.Types(), studiorule.Types(), card.Types(), presetdeck.Types(), npcdeck.Types(), board.Types(), npcmindset.Types(), npcavatar.Types(), starterset.Types())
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
	presetDeckReader := repository.NewPresetDeckReader()
	npcDeckReader := repository.NewNPCDeckReader()
	presetDeckIDs := identifier.New(registry, presetdeck.NewID)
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
	cards := command.NewCardHandler(store, cardIDs, now)
	presetDecks := command.NewPresetDeckHandler(store, presetDeckIDs, cardIDs, gameRule.GetDefault, now)
	npcDecks := command.NewNPCDeckHandler(store, npcDeckIDs, cardIDs, gameRule.GetDefault, now)
	boards := command.NewBoardHandler(store, boardIDs, studioRule.GetDefault, now)
	npcMindsets := command.NewNPCMindsetHandler(store, npcMindsetIDs, now)
	npcAvatars := command.NewNPCAvatarHandler(store, npcAvatarIDs, npcDeckIDs, npcMindsetIDs, now)
	starterSets := command.NewStarterSetHandler(store, starterSetIDs, presetDeckIDs, boardIDs, npcAvatarIDs, now)
	return &Studio{
		config:           config,
		operators:        operators,
		operatorList:     operatorList,
		operatorIDs:      operatorIDs,
		gameRule:         gameRule,
		gameRuleQuery:    query.NewGameRuleHandler(gameRuleReader.List, gameRuleReader.Get),
		gameRuleIDs:      gameRuleIDs,
		studioRule:       studioRule,
		studioRuleQuery:  query.NewStudioRuleHandler(studioRuleReader.List, studioRuleReader.Get),
		studioRuleIDs:    studioRuleIDs,
		cards:            cards,
		cardQuery:        query.NewCardHandler(cardReader.List, cardReader.Get),
		cardIDs:          cardIDs,
		presetDecks:      presetDecks,
		presetDeckQuery:  query.NewPresetDeckHandler(presetDeckReader.List, presetDeckReader.Get),
		presetDeckIDs:    presetDeckIDs,
		npcDecks:         npcDecks,
		npcDeckQuery:     query.NewNPCDeckHandler(npcDeckReader.List, npcDeckReader.Get),
		npcDeckIDs:       npcDeckIDs,
		boards:           boards,
		boardQuery:       query.NewBoardHandler(boardReader.List, boardReader.Get, studioRule.GetDefault),
		boardIDs:         boardIDs,
		npcMindsets:      npcMindsets,
		npcMindsetQuery:  query.NewNPCMindsetHandler(npcMindsetReader.List, npcMindsetReader.Get),
		npcMindsetIDs:    npcMindsetIDs,
		npcAvatars:       npcAvatars,
		npcAvatarQuery:   query.NewNPCAvatarHandler(npcAvatarReader.List, npcAvatarReader.Get),
		npcAvatarIDs:     npcAvatarIDs,
		starterSets:      starterSets,
		starterSetQuery:  query.NewStarterSetHandler(starterSetReader.List, starterSetReader.Get),
		starterSetIDs:    starterSetIDs,
		publications:     command.NewPublicationHandler(cards, presetDecks, npcDecks, boards, npcMindsets, npcAvatars, starterSets),
		publicationQuery: query.NewPublicationHandler(repository.NewPublicationReader().List),
	}, nil
}

func (c *Studio) RegisterProjections(hub *eventdriven.Hub, subscribers Subscribers) error {
	operators := repository.NewOperatorWriter(c.operatorIDs)
	gameRule := repository.NewGameRuleWriter(c.gameRuleIDs)
	studioRule := repository.NewStudioRuleWriter(c.studioRuleIDs)
	cards := repository.NewCardWriter(c.cardIDs, c.operatorIDs)
	presetDecks := repository.NewPresetDeckWriter(c.presetDeckIDs, c.cardIDs, c.operatorIDs)
	npcDecks := repository.NewNPCDeckWriter(c.npcDeckIDs, c.cardIDs, c.operatorIDs)
	boards := repository.NewBoardWriter(c.boardIDs, c.operatorIDs)
	npcMindsets := repository.NewNPCMindsetWriter(c.npcMindsetIDs, c.operatorIDs)
	npcAvatars := repository.NewNPCAvatarWriter(c.npcAvatarIDs, c.npcDeckIDs, c.npcMindsetIDs, c.operatorIDs)
	starterSets := repository.NewStarterSetWriter(c.starterSetIDs, c.presetDeckIDs, c.boardIDs, c.npcAvatarIDs, c.operatorIDs)
	return errors.Join(
		hub.RegisterProjection(eventdriven.Projection{
			Subscriber: subscribers.Operators,
			// 単位はオペレーター。登録が先に当たり、紐づけはその後になる
			Subscriptions: []eventdriven.Subscription{
				eventdriven.On(func(e *operator.RegisteredEvent) eventdriven.Unit { return idUnit(e.OperatorID) }),
				eventdriven.On(func(e *operator.AccountLinkedEvent) eventdriven.Unit { return idUnit(e.OperatorID) }),
			},
			Apply: func(ctx context.Context, _ int64, event domain.Event) error {
				return applyOperator(ctx, operators, event)
			},
		}),
		hub.RegisterProjection(eventdriven.Projection{
			Subscriber: subscribers.GameRule,
			// 単位はルール。同じ単位で id の順に当たり、登録が必ず先になる
			Subscriptions: []eventdriven.Subscription{
				eventdriven.On(func(e *gamerule.RegisteredEvent) eventdriven.Unit { return idUnit(e.GameRuleID) }),
				eventdriven.On(func(e *gamerule.PlayerSpecChangedEvent) eventdriven.Unit { return idUnit(e.GameRuleID) }),
				eventdriven.On(func(e *gamerule.MatchSpecChangedEvent) eventdriven.Unit { return idUnit(e.GameRuleID) }),
			},
			Apply: func(ctx context.Context, position int64, event domain.Event) error {
				return applyGameRule(ctx, gameRule, position, event)
			},
		}),
		hub.RegisterProjection(eventdriven.Projection{
			Subscriber: subscribers.StudioRule,
			// 単位の決め方は game_rules と同じ
			Subscriptions: []eventdriven.Subscription{
				eventdriven.On(func(e *studiorule.RegisteredEvent) eventdriven.Unit { return idUnit(e.StudioRuleID) }),
				eventdriven.On(func(e *studiorule.BoardSpecChangedEvent) eventdriven.Unit { return idUnit(e.StudioRuleID) }),
			},
			Apply: func(ctx context.Context, position int64, event domain.Event) error {
				return applyStudioRule(ctx, studioRule, position, event)
			},
		}),
		hub.RegisterProjection(eventdriven.Projection{
			Subscriber: subscribers.Cards,
			// 単位はカード。同じ単位で id の順に当たり、登録が必ず先になる
			Subscriptions: cardSubscriptions(),
			Apply: func(ctx context.Context, position int64, event domain.Event) error {
				return applyCard(ctx, cards, position, event)
			},
		}),
		hub.RegisterProjection(eventdriven.Projection{
			Subscriber: subscribers.PresetDecks,
			// 単位はデッキ。同じ単位で id の順に当たり、登録が必ず先になる
			Subscriptions: []eventdriven.Subscription{
				eventdriven.On(func(e *presetdeck.RegisteredEvent) eventdriven.Unit { return idUnit(e.PresetDeckID) }),
				eventdriven.On(func(e *presetdeck.NameChangedEvent) eventdriven.Unit { return idUnit(e.PresetDeckID) }),
				eventdriven.On(func(e *presetdeck.CardCountsChangedEvent) eventdriven.Unit { return idUnit(e.PresetDeckID) }),
				eventdriven.On(func(e *presetdeck.PublishedEvent) eventdriven.Unit { return idUnit(e.PresetDeckID) }),
				eventdriven.On(func(e *presetdeck.AvailabilityChangedEvent) eventdriven.Unit { return idUnit(e.PresetDeckID) }),
				eventdriven.On(func(e *presetdeck.DeletedEvent) eventdriven.Unit { return idUnit(e.PresetDeckID) }),
			},
			Apply: func(ctx context.Context, position int64, event domain.Event) error {
				if _, ok := event.(*presetdeck.RegisteredEvent); ok {
					return presetDecks.Upsert(ctx, readmodel.Deck{}.EvolvePresetDeck(position, event))
				}
				presetDeckID, ok := presetDeckIDOf(event)
				if !ok {
					return fmt.Errorf("studio: preset_decks does not apply %s", event.EventType())
				}
				return evolveDeck(ctx, presetDecks, presetDeckID, func(state readmodel.Deck) readmodel.Deck {
					return state.EvolvePresetDeck(position, event)
				})
			},
		}),
		hub.RegisterProjection(eventdriven.Projection{
			Subscriber: subscribers.NPCDecks,
			// 単位の決め方は preset_decks と同じ
			Subscriptions: []eventdriven.Subscription{
				eventdriven.On(func(e *npcdeck.RegisteredEvent) eventdriven.Unit { return idUnit(e.NPCDeckID) }),
				eventdriven.On(func(e *npcdeck.NameChangedEvent) eventdriven.Unit { return idUnit(e.NPCDeckID) }),
				eventdriven.On(func(e *npcdeck.CardCountsChangedEvent) eventdriven.Unit { return idUnit(e.NPCDeckID) }),
				eventdriven.On(func(e *npcdeck.PublishedEvent) eventdriven.Unit { return idUnit(e.NPCDeckID) }),
				eventdriven.On(func(e *npcdeck.AvailabilityChangedEvent) eventdriven.Unit { return idUnit(e.NPCDeckID) }),
				eventdriven.On(func(e *npcdeck.DeletedEvent) eventdriven.Unit { return idUnit(e.NPCDeckID) }),
			},
			Apply: func(ctx context.Context, position int64, event domain.Event) error {
				if _, ok := event.(*npcdeck.RegisteredEvent); ok {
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
			// 単位はボード。同じ単位で id の順に当たり、登録が必ず先になる
			Subscriptions: []eventdriven.Subscription{
				eventdriven.On(func(e *board.RegisteredEvent) eventdriven.Unit { return idUnit(e.BoardID) }),
				eventdriven.On(func(e *board.NameChangedEvent) eventdriven.Unit { return idUnit(e.BoardID) }),
				eventdriven.On(func(e *board.LayoutChangedEvent) eventdriven.Unit { return idUnit(e.BoardID) }),
				eventdriven.On(func(e *board.DefaultRulesChangedEvent) eventdriven.Unit { return idUnit(e.BoardID) }),
				eventdriven.On(func(e *board.PublishedEvent) eventdriven.Unit { return idUnit(e.BoardID) }),
				eventdriven.On(func(e *board.AvailabilityChangedEvent) eventdriven.Unit { return idUnit(e.BoardID) }),
				eventdriven.On(func(e *board.DeletedEvent) eventdriven.Unit { return idUnit(e.BoardID) }),
			},
			Apply: func(ctx context.Context, position int64, event domain.Event) error {
				return applyBoard(ctx, boards, position, event)
			},
		}),
		hub.RegisterProjection(eventdriven.Projection{
			Subscriber: subscribers.NPCMindsets,
			// 単位の決め方は boards と同じ
			Subscriptions: []eventdriven.Subscription{
				eventdriven.On(func(e *npcmindset.RegisteredEvent) eventdriven.Unit { return idUnit(e.NPCMindsetID) }),
				eventdriven.On(func(e *npcmindset.NameChangedEvent) eventdriven.Unit { return idUnit(e.NPCMindsetID) }),
				eventdriven.On(func(e *npcmindset.ActionWeightsChangedEvent) eventdriven.Unit {
					return idUnit(e.NPCMindsetID)
				}),
				eventdriven.On(func(e *npcmindset.CriterionWeightsChangedEvent) eventdriven.Unit {
					return idUnit(e.NPCMindsetID)
				}),
				eventdriven.On(func(e *npcmindset.PublishedEvent) eventdriven.Unit { return idUnit(e.NPCMindsetID) }),
				eventdriven.On(func(e *npcmindset.AvailabilityChangedEvent) eventdriven.Unit { return idUnit(e.NPCMindsetID) }),
				eventdriven.On(func(e *npcmindset.DeletedEvent) eventdriven.Unit { return idUnit(e.NPCMindsetID) }),
			},
			Apply: func(ctx context.Context, position int64, event domain.Event) error {
				return applyNPCMindset(ctx, npcMindsets, position, event)
			},
		}),
		hub.RegisterProjection(eventdriven.Projection{
			Subscriber: subscribers.NPCAvatars,
			// 単位の決め方は boards と同じ
			Subscriptions: []eventdriven.Subscription{
				eventdriven.On(func(e *npcavatar.RegisteredEvent) eventdriven.Unit { return idUnit(e.NPCAvatarID) }),
				eventdriven.On(func(e *npcavatar.NameChangedEvent) eventdriven.Unit { return idUnit(e.NPCAvatarID) }),
				eventdriven.On(func(e *npcavatar.DecksUnassignedEvent) eventdriven.Unit { return idUnit(e.NPCAvatarID) }),
				eventdriven.On(func(e *npcavatar.DecksAssignedEvent) eventdriven.Unit { return idUnit(e.NPCAvatarID) }),
				eventdriven.On(func(e *npcavatar.MindsetsUnassignedEvent) eventdriven.Unit {
					return idUnit(e.NPCAvatarID)
				}),
				eventdriven.On(func(e *npcavatar.MindsetsAssignedEvent) eventdriven.Unit { return idUnit(e.NPCAvatarID) }),
				eventdriven.On(func(e *npcavatar.PublishedEvent) eventdriven.Unit { return idUnit(e.NPCAvatarID) }),
				eventdriven.On(func(e *npcavatar.AvailabilityChangedEvent) eventdriven.Unit { return idUnit(e.NPCAvatarID) }),
				eventdriven.On(func(e *npcavatar.DeletedEvent) eventdriven.Unit { return idUnit(e.NPCAvatarID) }),
			},
			Apply: func(ctx context.Context, position int64, event domain.Event) error {
				return applyNPCAvatar(ctx, npcAvatars, position, event)
			},
		}),
		hub.RegisterProjection(eventdriven.Projection{
			Subscriber: subscribers.StarterSets,
			// 単位の決め方は boards と同じ
			Subscriptions: []eventdriven.Subscription{
				eventdriven.On(func(e *starterset.RegisteredEvent) eventdriven.Unit { return idUnit(e.StarterSetID) }),
				eventdriven.On(func(e *starterset.NameChangedEvent) eventdriven.Unit { return idUnit(e.StarterSetID) }),
				eventdriven.On(func(e *starterset.UnlockPresetDecksUnassignedEvent) eventdriven.Unit {
					return idUnit(e.StarterSetID)
				}),
				eventdriven.On(func(e *starterset.UnlockPresetDecksAssignedEvent) eventdriven.Unit { return idUnit(e.StarterSetID) }),
				eventdriven.On(func(e *starterset.UnlockBoardsUnassignedEvent) eventdriven.Unit {
					return idUnit(e.StarterSetID)
				}),
				eventdriven.On(func(e *starterset.UnlockBoardsAssignedEvent) eventdriven.Unit {
					return idUnit(e.StarterSetID)
				}),
				eventdriven.On(func(e *starterset.UnlockNPCAvatarsUnassignedEvent) eventdriven.Unit {
					return idUnit(e.StarterSetID)
				}),
				eventdriven.On(func(e *starterset.UnlockNPCAvatarsAssignedEvent) eventdriven.Unit {
					return idUnit(e.StarterSetID)
				}),
				eventdriven.On(func(e *starterset.PublishedEvent) eventdriven.Unit { return idUnit(e.StarterSetID) }),
				eventdriven.On(func(e *starterset.AvailabilityChangedEvent) eventdriven.Unit { return idUnit(e.StarterSetID) }),
				eventdriven.On(func(e *starterset.DeletedEvent) eventdriven.Unit { return idUnit(e.StarterSetID) }),
			},
			Apply: func(ctx context.Context, position int64, event domain.Event) error {
				return applyStarterSet(ctx, starterSets, position, event)
			},
		}),
	)
}

// 当て方は applyBoard と同じ
func applyStarterSet(ctx context.Context, starterSets *repository.StarterSetWriter, position int64, event domain.Event) error {
	if _, ok := event.(*starterset.RegisteredEvent); ok {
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
	case *starterset.NameChangedEvent:
		return e.StarterSetID, true
	case *starterset.UnlockPresetDecksUnassignedEvent:
		return e.StarterSetID, true
	case *starterset.UnlockPresetDecksAssignedEvent:
		return e.StarterSetID, true
	case *starterset.UnlockBoardsUnassignedEvent:
		return e.StarterSetID, true
	case *starterset.UnlockBoardsAssignedEvent:
		return e.StarterSetID, true
	case *starterset.UnlockNPCAvatarsUnassignedEvent:
		return e.StarterSetID, true
	case *starterset.UnlockNPCAvatarsAssignedEvent:
		return e.StarterSetID, true
	case *starterset.PublishedEvent:
		return e.StarterSetID, true
	case *starterset.AvailabilityChangedEvent:
		return e.StarterSetID, true
	case *starterset.DeletedEvent:
		return e.StarterSetID, true
	}
	return 0, false
}

// 当て方は applyBoard と同じ
func applyNPCAvatar(ctx context.Context, npcAvatars *repository.NPCAvatarWriter, position int64, event domain.Event) error {
	if _, ok := event.(*npcavatar.RegisteredEvent); ok {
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
	case *npcavatar.NameChangedEvent:
		return e.NPCAvatarID, true
	case *npcavatar.DecksUnassignedEvent:
		return e.NPCAvatarID, true
	case *npcavatar.DecksAssignedEvent:
		return e.NPCAvatarID, true
	case *npcavatar.MindsetsUnassignedEvent:
		return e.NPCAvatarID, true
	case *npcavatar.MindsetsAssignedEvent:
		return e.NPCAvatarID, true
	case *npcavatar.PublishedEvent:
		return e.NPCAvatarID, true
	case *npcavatar.AvailabilityChangedEvent:
		return e.NPCAvatarID, true
	case *npcavatar.DeletedEvent:
		return e.NPCAvatarID, true
	}
	return 0, false
}

// 当て方は applyBoard と同じ
func applyNPCMindset(ctx context.Context, npcMindsets *repository.NPCMindsetWriter, position int64, event domain.Event) error {
	if _, ok := event.(*npcmindset.RegisteredEvent); ok {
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
	case *npcmindset.NameChangedEvent:
		return e.NPCMindsetID, true
	case *npcmindset.ActionWeightsChangedEvent:
		return e.NPCMindsetID, true
	case *npcmindset.CriterionWeightsChangedEvent:
		return e.NPCMindsetID, true
	case *npcmindset.PublishedEvent:
		return e.NPCMindsetID, true
	case *npcmindset.AvailabilityChangedEvent:
		return e.NPCMindsetID, true
	case *npcmindset.DeletedEvent:
		return e.NPCMindsetID, true
	}
	return 0, false
}

// 登録は空の状態から行を作り、ほかは今の行に当てる（行が無ければ repository.ErrBoardNotProjected で止まり、受け箱に残る）。
// 削除を当てたら行を消す
func applyBoard(ctx context.Context, boards *repository.BoardWriter, position int64, event domain.Event) error {
	if _, ok := event.(*board.RegisteredEvent); ok {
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
	case *board.NameChangedEvent:
		return e.BoardID, true
	case *board.LayoutChangedEvent:
		return e.BoardID, true
	case *board.DefaultRulesChangedEvent:
		return e.BoardID, true
	case *board.PublishedEvent:
		return e.BoardID, true
	case *board.AvailabilityChangedEvent:
		return e.BoardID, true
	case *board.DeletedEvent:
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

// 登録より後のプリセットデッキのイベントが指すデッキ（共通の口を持たせない理由は cardIDOf と同じ）
func presetDeckIDOf(event domain.Event) (presetdeck.ID, bool) {
	switch e := event.(type) {
	case *presetdeck.NameChangedEvent:
		return e.PresetDeckID, true
	case *presetdeck.CardCountsChangedEvent:
		return e.PresetDeckID, true
	case *presetdeck.PublishedEvent:
		return e.PresetDeckID, true
	case *presetdeck.AvailabilityChangedEvent:
		return e.PresetDeckID, true
	case *presetdeck.DeletedEvent:
		return e.PresetDeckID, true
	}
	return 0, false
}

func npcDeckIDOf(event domain.Event) (npcdeck.ID, bool) {
	switch e := event.(type) {
	case *npcdeck.NameChangedEvent:
		return e.NPCDeckID, true
	case *npcdeck.CardCountsChangedEvent:
		return e.NPCDeckID, true
	case *npcdeck.PublishedEvent:
		return e.NPCDeckID, true
	case *npcdeck.AvailabilityChangedEvent:
		return e.NPCDeckID, true
	case *npcdeck.DeletedEvent:
		return e.NPCDeckID, true
	}
	return 0, false
}

func cardSubscriptions() []eventdriven.Subscription {
	return []eventdriven.Subscription{
		eventdriven.On(func(e *card.CreatureRegisteredEvent) eventdriven.Unit { return idUnit(e.CardID) }),
		eventdriven.On(func(e *card.ItemRegisteredEvent) eventdriven.Unit { return idUnit(e.CardID) }),
		eventdriven.On(func(e *card.SpellRegisteredEvent) eventdriven.Unit { return idUnit(e.CardID) }),
		eventdriven.On(func(e *card.NameChangedEvent) eventdriven.Unit { return idUnit(e.CardID) }),
		eventdriven.On(func(e *card.CreaturePublishedEvent) eventdriven.Unit { return idUnit(e.CardID) }),
		eventdriven.On(func(e *card.ItemPublishedEvent) eventdriven.Unit { return idUnit(e.CardID) }),
		eventdriven.On(func(e *card.SpellPublishedEvent) eventdriven.Unit { return idUnit(e.CardID) }),
		eventdriven.On(func(e *card.AvailabilityChangedEvent) eventdriven.Unit { return idUnit(e.CardID) }),
		eventdriven.On(func(e *card.CostChangedEvent) eventdriven.Unit { return idUnit(e.CardID) }),
		eventdriven.On(func(e *card.RarityChangedEvent) eventdriven.Unit { return idUnit(e.CardID) }),
		eventdriven.On(func(e *card.CreatureElementsChangedEvent) eventdriven.Unit { return idUnit(e.CardID) }),
		eventdriven.On(func(e *card.CreatureStatsChangedEvent) eventdriven.Unit { return idUnit(e.CardID) }),
		eventdriven.On(func(e *card.CreatureRestrictionsChangedEvent) eventdriven.Unit { return idUnit(e.CardID) }),
		eventdriven.On(func(e *card.CreatureEffectsChangedEvent) eventdriven.Unit { return idUnit(e.CardID) }),
		eventdriven.On(func(e *card.ItemCategoryChangedEvent) eventdriven.Unit { return idUnit(e.CardID) }),
		eventdriven.On(func(e *card.ItemEffectsChangedEvent) eventdriven.Unit { return idUnit(e.CardID) }),
		eventdriven.On(func(e *card.SpellEffectChangedEvent) eventdriven.Unit { return idUnit(e.CardID) }),
	}
}

// 登録は空の状態から行を作り、ほかは今の行に当てる（行が無ければ repository.ErrCardNotProjected で止まり、受け箱に残る）
func applyCard(ctx context.Context, cards *repository.CardWriter, position int64, event domain.Event) error {
	switch event.(type) {
	case *card.CreatureRegisteredEvent, *card.ItemRegisteredEvent, *card.SpellRegisteredEvent:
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
	case *card.NameChangedEvent:
		return e.CardID, true
	case *card.CreaturePublishedEvent:
		return e.CardID, true
	case *card.ItemPublishedEvent:
		return e.CardID, true
	case *card.SpellPublishedEvent:
		return e.CardID, true
	case *card.AvailabilityChangedEvent:
		return e.CardID, true
	case *card.CostChangedEvent:
		return e.CardID, true
	case *card.RarityChangedEvent:
		return e.CardID, true
	case *card.CreatureElementsChangedEvent:
		return e.CardID, true
	case *card.CreatureStatsChangedEvent:
		return e.CardID, true
	case *card.CreatureRestrictionsChangedEvent:
		return e.CardID, true
	case *card.CreatureEffectsChangedEvent:
		return e.CardID, true
	case *card.ItemCategoryChangedEvent:
		return e.CardID, true
	case *card.ItemEffectsChangedEvent:
		return e.CardID, true
	case *card.SpellEffectChangedEvent:
		return e.CardID, true
	}
	return 0, false
}

// 登録は空の状態から行を作り、ほかは今の行に当てる（行が無ければ repository.ErrOperatorNotProjected で止まり、受け箱に残る）
func applyOperator(ctx context.Context, operators *repository.OperatorWriter, event domain.Event) error {
	switch e := event.(type) {
	case *operator.RegisteredEvent:
		return operators.Upsert(ctx, readmodel.Operator{}.Evolve(e))
	case *operator.AccountLinkedEvent:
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
	if registered, ok := event.(*gamerule.RegisteredEvent); ok {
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
	if registered, ok := event.(*studiorule.RegisteredEvent); ok {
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
	case *gamerule.PlayerSpecChangedEvent:
		return e.GameRuleID, true
	case *gamerule.MatchSpecChangedEvent:
		return e.GameRuleID, true
	}
	return 0, false
}

func studioRuleIDOf(event domain.Event) (studiorule.ID, bool) {
	switch e := event.(type) {
	case *studiorule.BoardSpecChangedEvent:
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
		c.presetDecks, c.presetDeckQuery, c.npcDecks, c.npcDeckQuery, c.boards, c.boardQuery, c.npcMindsets, c.npcMindsetQuery,
		c.npcAvatars, c.npcAvatarQuery, c.starterSets, c.starterSetQuery, c.publications, c.publicationQuery)
	graphql.NewHandler(mux, resolver, db, c.config.Verifier, c.config.Issuer, c.operators)
}

// `app schema studio` が書く（入口の presentation の graphql パッケージは game と名前が重なり、cmd/app で並べて import できないため、
// サービスのパッケージから出す）
func WriteSchema(w io.Writer) {
	graphql.WriteSchema(w)
}
