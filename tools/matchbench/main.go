// 盤面ごとの対戦の負荷を測るコマンド（core#207）。開発の core_game に写したマスタ（make publish-master 済み）から、本番の対戦と同じ写し方で
// 全員 NPC の対戦を作り、DB に保存せずに最後まで回して、NPC の 1 手・ルート選択の query・イベントの数を盤面ごとに数える。
// 使い方は README の「盤面ごとの負荷を測る」
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"runtime/pprof"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/match"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdecision"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/room"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domaindef"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/identifier"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/game/application/command"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/game/infrastructure/repository"
)

func main() {
	boards := flag.String("boards", "チュートリアル,近道のある輪,見本の周回ボード,格子の盤", "測る盤面の名前（, で区切る）")
	games := flag.Int("games", 10, "盤面ごとの対戦の数")
	workers := flag.Int("workers", 4, "同時に回す対戦の数")
	avatar := flag.String("avatar", "ゴリガン", "席に座らせる NPC のアバターの名前（割り当てたデッキを席の順に交互に使う）")
	mindsets := flag.String("mindsets", "バランス,侵略型,育成型,バランス", "席の順の思考パターンの名前（席の数もこれで決まる）")
	cpuProfile := flag.String("cpuprofile", "", "CPU のプロファイルを書くファイル（go tool pprof で読む）")
	flag.DurationVar(&slowMove, "slow", 0, "この時間を超えた NPC の手を標準エラーに書き出す（0 なら書き出さない）")
	flag.Parse()
	if *cpuProfile != "" {
		file, err := os.Create(*cpuProfile)
		if err == nil {
			err = pprof.StartCPUProfile(file)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		defer pprof.StopCPUProfile()
	}
	if err := run(context.Background(), strings.Split(*boards, ","), *games, *workers, *avatar, strings.Split(*mindsets, ",")); err != nil {
		fmt.Fprintln(os.Stderr, err)
		pprof.StopCPUProfile()
		os.Exit(1)
	}
}

var slowMove time.Duration

func run(ctx context.Context, boardNames []string, games, workers int, avatarName string, mindsetNames []string) error {
	dsn := os.Getenv("GAME_DB_DSN")
	if dsn == "" {
		return errors.New("GAME_DB_DSN が要る（core のコンテナの中で動かす）")
	}
	db, err := rdb.Open(ctx, dsn)
	if err != nil {
		return err
	}
	defer db.Close()
	ctx = rdb.WithDB(ctx, db)
	registry, err := domaindef.Load(ctx)
	if err != nil {
		return err
	}
	entityRefs := identifier.NewEntityRefResolver(registry)
	sources := repository.NewMatchSourceReader(entityRefs)
	// 部屋と対戦のイベントストアは使わない（StartCommand だけを使い、保存しない）
	starter := command.NewMatchStartHandler(nil, nil, repository.NewGameRulesReader().Get, sources.Board, sources.PlayerDeckCards,
		sources.NPCDeckCards, sources.NPCMindset, sources.CardSpecs, nil, nil)
	seats, err := npcSeats(ctx, db, entityRefs, avatarName, mindsetNames)
	if err != nil {
		return err
	}
	fmt.Printf("## 盤面ごとの負荷（各 %d 戦・%d 席。NPC %s・思考パターン %s）\n\n", games, len(seats), avatarName, strings.Join(mindsetNames, "・"))
	fmt.Println("| 盤面 | 1 戦の時間 | イベント/戦 | NPC の 1 手 平均 / 95% / 最大（全体） | 分かれ道の手 | 振る前の手 | ほかの手 | 止まれるマス 平均 / 最大 | 狭めたルート 平均 / 最大 |")
	fmt.Println("|---|---|---|---|---|---|---|---|---|")
	for _, name := range boardNames {
		matchRules, err := boardRules(ctx, db, entityRefs, name)
		if err != nil {
			return err
		}
		matchID, err := match.NewID(1)
		if err != nil {
			return err
		}
		start, err := starter.StartCommand(ctx, matchID, seats, matchRules)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		total, err := measureBoard(start, games, workers)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		fmt.Printf("| %s | %s | %.0f | %s | %s | %s | %s | %s | %s |\n", name,
			(total.elapsed / time.Duration(games)).Round(time.Millisecond), float64(total.events)/float64(games),
			summary(total.all(), true), summary(total.moves[kindPath], true), summary(total.moves[kindRoll], true), summary(total.moves[kindOther], true),
			summary(total.pathStops, false), summary(total.pathCourses, false))
	}
	return nil
}

type moveKind int

const (
	kindPath moveKind = iota
	kindRoll
	kindOther
)

type stats struct {
	elapsed     time.Duration
	events      int
	moves       [3][]time.Duration
	pathStops   []time.Duration
	pathCourses []time.Duration
}

func (s *stats) add(o stats) {
	s.elapsed += o.elapsed
	s.events += o.events
	for i := range s.moves {
		s.moves[i] = append(s.moves[i], o.moves[i]...)
	}
	s.pathStops = append(s.pathStops, o.pathStops...)
	s.pathCourses = append(s.pathCourses, o.pathCourses...)
}

func (s *stats) all() []time.Duration {
	return slices.Concat(s.moves[kindPath], s.moves[kindRoll], s.moves[kindOther])
}

// 対戦は互いに関係しないので、種をチャネルで配って並べて回す
func measureBoard(start *match.StartCommand, games, workers int) (stats, error) {
	seeds := make(chan int)
	var mu sync.Mutex
	var total stats
	var failed error
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for seed := range seeds {
				one, err := play(start, uint64(seed))
				mu.Lock()
				if err != nil && failed == nil {
					failed = fmt.Errorf("seed %d: %w", seed, err)
				}
				total.add(one)
				mu.Unlock()
			}
		})
	}
	for seed := range games {
		seeds <- seed
	}
	close(seeds)
	wg.Wait()
	return total, failed
}

func play(start *match.StartCommand, seed uint64) (stats, error) {
	var result stats
	random := rand.New(rand.NewPCG(seed, seed))
	started := time.Now()
	var state match.State = match.InitialState()
	var decided match.Command = start
	for step := 0; ; step++ {
		if step >= 30000 {
			return result, errors.New("the match did not end")
		}
		events, err := match.Decide(state, decided, time.Time{}, random)
		if err != nil {
			return result, err
		}
		result.events += len(events)
		for _, event := range events {
			if state, err = match.Evolve(state, event); err != nil {
				return result, err
			}
		}
		current := state.(match.Match)
		if current.Phase == match.PhaseEnded {
			break
		}
		by, ok := current.AwaitingParticipant()
		if !ok {
			return result, errors.New("nobody is awaited")
		}
		kind := kindOther
		switch current.Phase {
		case match.PhaseChoosingPath:
			kind = kindPath
			if err := measurePathQueries(current, &result); err != nil {
				return result, err
			}
		case match.PhaseRolling:
			kind = kindRoll
		}
		chosen := time.Now()
		if decided, err = npcdecision.Choose(current, by, random); err != nil {
			return result, err
		}
		took := time.Since(chosen)
		result.moves[kind] = append(result.moves[kind], took)
		if slowMove > 0 && took > slowMove {
			lasting := ""
			if effect := current.Participants[by].LastingSpellEffect; effect != nil {
				lasting = fmt.Sprintf(" スペルの効果=%+v", effect.Effect)
			}
			fmt.Fprintf(os.Stderr, "重い手: 種 %d 段階 %s 残り %d 歩 領地 %d %s 選んだ %T%s\n", seed, current.Phase, current.RemainingSteps,
				current.TerritoryCount(by), took.Round(time.Millisecond), decided, lasting)
		}
	}
	result.elapsed = time.Since(started)
	return result, nil
}

// 画面のルート選択が読むもの: 止まれるマス（Match.pathStops）と、止まるマスごとの最初の狭めたルート（matchPathCourse）
func measurePathQueries(current match.Match, result *stats) error {
	started := time.Now()
	stops, err := current.PathStops()
	if err != nil {
		return err
	}
	result.pathStops = append(result.pathStops, time.Since(started))
	for _, stop := range stops {
		started := time.Now()
		if _, err := current.PathCourse(stop, nil); err != nil {
			return err
		}
		result.pathCourses = append(result.pathCourses, time.Since(started))
	}
	return nil
}

func summary(values []time.Duration, withP95 bool) string {
	if len(values) == 0 {
		return "—"
	}
	sorted := slices.Clone(values)
	slices.Sort(sorted)
	var sum time.Duration
	for _, value := range sorted {
		sum += value
	}
	average := sum / time.Duration(len(sorted))
	if !withP95 {
		return fmt.Sprintf("%s / %s", ms(average), ms(sorted[len(sorted)-1]))
	}
	p95 := sorted[min(len(sorted)-1, len(sorted)*95/100)]
	return fmt.Sprintf("%s / %s / %s", ms(average), ms(p95), ms(sorted[len(sorted)-1]))
}

func ms(value time.Duration) string {
	return fmt.Sprintf("%.1fms", float64(value.Microseconds())/1000)
}

// 名前で選んだ NPC のアバターを、思考パターンの数だけ席に座らせる。デッキはアバターに割り当てたものを席の順に交互に使う
func npcSeats(ctx context.Context, db *sql.DB, entityRefs entityResolver, avatarName string, mindsetNames []string) ([]room.SeatState, error) {
	var avatarPublic uuid.UUID
	var deckIDs []string
	var raw []byte
	if err := db.QueryRowContext(ctx, `SELECT npc_avatar_id, metadata->'decks' FROM npc_avatars WHERE metadata->>'name' = $1 AND status = 'published'`, avatarName).Scan(&avatarPublic, &raw); err != nil {
		return nil, fmt.Errorf("NPC のアバター %s: %w", avatarName, err)
	}
	if err := jsonStrings(raw, &deckIDs); err != nil || len(deckIDs) == 0 {
		return nil, fmt.Errorf("NPC のアバター %s にデッキが無い", avatarName)
	}
	avatarRef, err := internalID(ctx, entityRefs, avatarPublic)
	if err != nil {
		return nil, err
	}
	avatarID, err := npcavatar.NewID(avatarRef)
	if err != nil {
		return nil, err
	}
	seats := make([]room.SeatState, len(mindsetNames))
	for i, name := range mindsetNames {
		var mindsetPublic uuid.UUID
		if err := db.QueryRowContext(ctx, `SELECT npc_mindset_id FROM npc_mindsets WHERE metadata->>'name' = $1 AND status = 'published'`, name).Scan(&mindsetPublic); err != nil {
			return nil, fmt.Errorf("思考パターン %s: %w", name, err)
		}
		mindsetRef, err := internalID(ctx, entityRefs, mindsetPublic)
		if err != nil {
			return nil, err
		}
		mindsetID, err := npcmindset.NewID(mindsetRef)
		if err != nil {
			return nil, err
		}
		deckPublic, err := uuid.Parse(deckIDs[i%len(deckIDs)])
		if err != nil {
			return nil, err
		}
		deckRef, err := internalID(ctx, entityRefs, deckPublic)
		if err != nil {
			return nil, err
		}
		deckID, err := npcdeck.NewID(deckRef)
		if err != nil {
			return nil, err
		}
		choice := room.NewNPCSeatChoice(avatarID, deckID, mindsetID)
		seat := room.Seat{Kind: room.SeatKindNPC}
		seats[i] = room.SeatState{Seat: seat, Choice: &choice}
	}
	return seats, nil
}

// 名前で選んだ公開中のボードと、その既定のルール
func boardRules(ctx context.Context, db *sql.DB, entityRefs entityResolver, name string) (room.MatchRules, error) {
	var public uuid.UUID
	var r struct {
		TargetMagic, StartingMagic, LapBonus, CheckpointBonus, RoundLimit, DiceMin, DiceMax, BaseLandValue, LapBonusPerTerritory int
	}
	err := db.QueryRowContext(ctx, `SELECT board_id,
		(metadata->'default_rules'->>'target_magic')::int, (metadata->'default_rules'->>'starting_magic')::int,
		(metadata->'default_rules'->>'lap_bonus')::int, (metadata->'default_rules'->>'checkpoint_bonus')::int,
		(metadata->'default_rules'->>'round_limit')::int, (metadata->'default_rules'->>'dice_min')::int,
		(metadata->'default_rules'->>'dice_max')::int, (metadata->'default_rules'->>'base_land_value')::int,
		(metadata->'default_rules'->>'lap_bonus_per_territory')::int
		FROM boards WHERE metadata->>'name' = $1 AND status = 'published'`, name).Scan(&public,
		&r.TargetMagic, &r.StartingMagic, &r.LapBonus, &r.CheckpointBonus, &r.RoundLimit, &r.DiceMin, &r.DiceMax, &r.BaseLandValue, &r.LapBonusPerTerritory)
	if err != nil {
		return room.MatchRules{}, fmt.Errorf("ボード %s: %w", name, err)
	}
	ref, err := internalID(ctx, entityRefs, public)
	if err != nil {
		return room.MatchRules{}, err
	}
	boardID, err := board.NewID(ref)
	if err != nil {
		return room.MatchRules{}, err
	}
	return room.NewMatchRules(boardID, r.TargetMagic, r.StartingMagic, r.LapBonus, r.CheckpointBonus, r.RoundLimit, r.DiceMin, r.DiceMax, r.BaseLandValue, r.LapBonusPerTerritory)
}

type entityResolver = domain.EntityRefResolver

// 写したマスタの公開 ID から、game の内部 ID を引く
func internalID(ctx context.Context, entityRefs entityResolver, public uuid.UUID) (int64, error) {
	ref, err := entityRefs.Resolve(ctx, public)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", public, err)
	}
	return ref.ID(), nil
}

func jsonStrings(raw []byte, values *[]string) error {
	return json.Unmarshal(raw, values)
}
