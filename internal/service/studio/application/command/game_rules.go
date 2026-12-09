package command

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/gamerules"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/player"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/input"
)

// presentation 層から受け取る素の値。項目名は入力の項目のパス（GameRulesValuesInput の Field の値）と対にする
type GameRulesValuesInput struct {
	MaxDecks                         int
	MaxAvatars                       int
	TotalCardCount                   int
	MaxCardDuplicates                int
	MinPlayers                       int
	MaxPlayers                       int
	MaxHandCards                     int
	StartingHandCards                int
	RewardCardsByRank                []int
	LandLevelMultipliers             []int
	ChainMultipliers                 []int
	TollPercentage                   int
	RelinquishPercentage             int
	TerrainBonusPerLevel             int
	AdjacentTerritoryBonus           int
	LapHitPointsRecovery             int
	LandElementChangeMultiplier      int
	MultiLandElementChangeMultiplier int
}

type GameRulesHandler struct {
	store      domain.EventStore
	identifier domain.Identifier[gamerules.ID]
	now        func() time.Time
}

func NewGameRulesHandler(store domain.EventStore, identifier domain.Identifier[gamerules.ID], now func() time.Time) *GameRulesHandler {
	return &GameRulesHandler{store: store, identifier: identifier, now: now}
}

// 登録したルールの公開 ID を返す。入力の誤りは input.Errors、名前が使われていれば ErrGameRulesNameAlreadyInUse
func (c *GameRulesHandler) Register(ctx context.Context, nameValue string, values GameRulesValuesInput) (uuid.UUID, error) {
	name, nameErr := newGameRulesName(nameValue)
	rules, rulesErr := newGameRules(values)
	invalid := input.Errors{}
	for _, err := range []error{nameErr, rulesErr} {
		if errs, ok := input.AsErrors(err); ok {
			invalid = append(invalid, errs...)
		} else if err != nil {
			return uuid.Nil, err
		}
	}
	if len(invalid) > 0 {
		return uuid.Nil, invalid
	}
	publicID, err := c.register(ctx, name, rules)
	if errors.Is(err, gamerules.ErrGameRulesNameAlreadyRegistered) || errors.Is(err, domain.ErrConflict) {
		// 同じ名前の登録が同時に来て先を越されたのも、名前が使われていたのと同じ
		return uuid.Nil, ErrGameRulesNameAlreadyInUse
	}
	return publicID, err
}

// 起動時に呼ぶ。ルールを一度も登録していないときだけ、既定の名前と値で登録し、登録したかを返す。
// 判断は GameRulesTag の種類だけで読む。値を決めずに読むのは、この起動時の 1 回だけ（README の「境界の決め方」）
func (c *GameRulesHandler) RegisterInitial(ctx context.Context) (bool, error) {
	registered, err := c.store.HasTagType(ctx, gamerules.GameRulesTagType())
	if err != nil || registered {
		return false, err
	}
	name, err := gamerules.NewName(gamerules.DefaultName)
	if err != nil {
		return false, err
	}
	if _, err := c.register(ctx, name, gamerules.Defaults()); err != nil {
		// 同じ設定の複数台が同時に起動して先を越された。同じ名前のタグを取り合うので、後の台は衝突するか、名簿に載った名前を見る
		if errors.Is(err, gamerules.ErrGameRulesNameAlreadyRegistered) || errors.Is(err, domain.ErrConflict) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (c *GameRulesHandler) register(ctx context.Context, name gamerules.Name, rules gamerules.Rules) (uuid.UUID, error) {
	// 取引の外で読む理由は OperatorHandler.register と同じ
	loaded, err := c.store.Load(ctx, gamerules.GameRulesNameTag(name))
	if err != nil {
		return uuid.Nil, err
	}
	nameState, err := gamerules.EvolveGameRulesName(name, loaded)
	if err != nil {
		return uuid.Nil, err
	}
	// 発行した ID とイベントを同じ取引で確定する（登録できなければ、ID も残さない）
	return rdb.Transact(ctx, func(ctx context.Context) (uuid.UUID, error) {
		gameRulesID, publicID, err := c.identifier.Issue(ctx)
		if err != nil {
			return uuid.Nil, err
		}
		now := c.now()
		// 新しいルールは Load せず、初期状態から判定する（発行したばかりの ID のタグには、まだ誰も書いていない）
		rulesState := gamerules.GameRulesInitialState(gameRulesID)
		registered, err := gamerules.DecideGameRulesRegister(rulesState, gamerules.GameRulesRegisterCommand{PublicID: publicID, Rules: rules}, now)
		if err != nil {
			return uuid.Nil, err
		}
		nameRegistered, err := gamerules.DecideGameRulesNameRegister(nameState, gamerules.GameRulesNameRegisterCommand{GameRulesID: gameRulesID, Name: name}, now)
		if err != nil {
			return uuid.Nil, err
		}
		versions, err := domain.MergeVersions(rulesState, nameState)
		if err != nil {
			return uuid.Nil, err
		}
		if _, err := c.store.Save(ctx, versions, append(registered, nameRegistered...)); err != nil {
			return uuid.Nil, err
		}
		return publicID, nil
	})
}

func newGameRulesName(value string) (gamerules.Name, error) {
	name, err := gamerules.NewName(value)
	switch {
	case errors.Is(err, gamerules.ErrNameEmpty):
		return "", input.Errors{&input.Required{Field: "name"}}
	case errors.Is(err, gamerules.ErrNameTooLong):
		return "", input.Errors{&input.TooLong{Field: "name", Max: gamerules.MaxNameLength}}
	}
	return name, err
}

// 1 段目で値ごとの下限と一覧の空を確かめ、満たしたときだけ 2 段目で項目をまたぐ決まりを確かめる（前の段の誤りがあると、またぐ決まりの誤りが意味を持たないため）
func newGameRules(values GameRulesValuesInput) (gamerules.Rules, error) {
	v := gameRulesValueBuilder{}
	maxDecks := buildValue(&v, "player.maxDecks", values.MaxDecks, player.NewMaxDecks)
	maxAvatars := buildValue(&v, "player.maxAvatars", values.MaxAvatars, player.NewMaxAvatars)
	totalCardCount := buildValue(&v, "deck.totalCardCount", values.TotalCardCount, card.NewDeckTotalCount)
	maxCardDuplicates := buildValue(&v, "deck.maxCardDuplicates", values.MaxCardDuplicates, card.NewMaxDeckQuantity)
	minPlayers := buildValue(&v, "match.minPlayers", values.MinPlayers, gamerules.NewMinPlayers)
	maxPlayers := buildValue(&v, "match.maxPlayers", values.MaxPlayers, gamerules.NewMaxPlayers)
	maxHandCards := buildValue(&v, "match.maxHandCards", values.MaxHandCards, gamerules.NewMaxHandCards)
	startingHandCards := buildValue(&v, "match.startingHandCards", values.StartingHandCards, gamerules.NewStartingHandCards)
	rewardCardsByRank := buildList(&v, "match.rewardCardsByRank", values.RewardCardsByRank, gamerules.NewRewardCardsByRank)
	landLevelMultipliers := buildList(&v, "match.landLevelMultipliers", values.LandLevelMultipliers, gamerules.NewLandLevelMultipliers)
	chainMultipliers := buildList(&v, "match.chainMultipliers", values.ChainMultipliers, gamerules.NewChainMultipliers)
	tollPercentage := buildValue(&v, "match.tollPercentage", values.TollPercentage, gamerules.NewTollPercentage)
	relinquishPercentage := buildValue(&v, "match.relinquishPercentage", values.RelinquishPercentage, gamerules.NewRelinquishPercentage)
	terrainBonusPerLevel := buildValue(&v, "match.terrainBonusPerLevel", values.TerrainBonusPerLevel, gamerules.NewTerrainBonusPerLevel)
	adjacentTerritoryBonus := buildValue(&v, "match.adjacentTerritoryBonus", values.AdjacentTerritoryBonus, gamerules.NewAdjacentTerritoryBonus)
	lapHitPointsRecovery := buildValue(&v, "match.lapHitPointsRecovery", values.LapHitPointsRecovery, gamerules.NewLapHitPointsRecovery)
	landElementChangeMultiplier := buildValue(&v, "match.landElementChangeMultiplier", values.LandElementChangeMultiplier, gamerules.NewLandElementChangeMultiplier)
	multiLandElementChangeMultiplier := buildValue(&v, "match.multiLandElementChangeMultiplier", values.MultiLandElementChangeMultiplier, gamerules.NewLandElementChangeMultiplier)
	if len(v.invalid) > 0 {
		return gamerules.Rules{}, v.invalid
	}
	rules, err := gamerules.New(
		gamerules.Player{MaxDecks: maxDecks, MaxAvatars: maxAvatars},
		gamerules.Deck{TotalCardCount: totalCardCount, MaxCardDuplicates: maxCardDuplicates},
		gamerules.Match{
			MinPlayers: minPlayers, MaxPlayers: maxPlayers, MaxHandCards: maxHandCards, StartingHandCards: startingHandCards,
			RewardCardsByRank: rewardCardsByRank, LandLevelMultipliers: landLevelMultipliers, ChainMultipliers: chainMultipliers,
			TollPercentage: tollPercentage, RelinquishPercentage: relinquishPercentage,
			TerrainBonusPerLevel: terrainBonusPerLevel, AdjacentTerritoryBonus: adjacentTerritoryBonus, LapHitPointsRecovery: lapHitPointsRecovery,
			LandElementChangeMultiplier: landElementChangeMultiplier, MultiLandElementChangeMultiplier: multiLandElementChangeMultiplier,
		},
	)
	if err == nil {
		return rules, nil
	}
	invalid := input.Errors{}
	if errors.Is(err, gamerules.ErrMaxPlayersBelowMinPlayers) {
		invalid = append(invalid, &input.LessThan{Field: "match.maxPlayers", Than: "match.minPlayers"})
	}
	if errors.Is(err, gamerules.ErrStartingHandCardsAboveMaxHandCards) {
		invalid = append(invalid, &input.GreaterThan{Field: "match.startingHandCards", Than: "match.maxHandCards"})
	}
	if errors.Is(err, gamerules.ErrStartingHandCardsAboveDeckTotalCount) {
		invalid = append(invalid, &input.GreaterThan{Field: "match.startingHandCards", Than: "deck.totalCardCount"})
	}
	// 一覧の空は 1 段目で止めているので、ここに来るのはまたぐ決まりだけ。ほかが残るのはコードの誤り
	if len(invalid) == 0 {
		return gamerules.Rules{}, fmt.Errorf("command: unexpected game rules error: %w", err)
	}
	return gamerules.Rules{}, invalid
}

// 値ごとの誤りを集める。値の生成関数はどれも「1 以上」だけを確かめるので、誤りは下限 1 の TooSmall に写す
type gameRulesValueBuilder struct {
	invalid input.Errors
}

func buildValue[T any](b *gameRulesValueBuilder, field string, value int, newValue func(int) (T, error)) T {
	built, err := newValue(value)
	if err != nil {
		b.invalid = append(b.invalid, &input.TooSmall{Field: field, Min: 1})
	}
	return built
}

// 空の一覧は Required、下限を満たさない要素は番号つきの項目（例 match.chainMultipliers.0）の TooSmall。
// 要素ごとに 1 つだけの一覧として生成関数に通すのは、要素の決まりをここに書き写さないため
func buildList[T any](b *gameRulesValueBuilder, field string, values []int, newList func(...int) (T, error)) T {
	var zero T
	if len(values) == 0 {
		b.invalid = append(b.invalid, &input.Required{Field: field})
		return zero
	}
	invalid := false
	for i, value := range values {
		if _, err := newList(value); err != nil {
			b.invalid = append(b.invalid, &input.TooSmall{Field: fmt.Sprintf("%s.%d", field, i), Min: 1})
			invalid = true
		}
	}
	if invalid {
		return zero
	}
	built, err := newList(values...)
	if err != nil {
		return zero
	}
	return built
}
