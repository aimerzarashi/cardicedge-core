package command

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/gamerule"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/player"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/authentication"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/command/boundary"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/input"
)

// presentation 層から受け取る素の値。項目名は入力の項目のパス（maxDecks 等）と対にする
type GameRulePlayerSpecInput struct {
	MaxDecks   int
	MaxAvatars int
}

// GameRulePlayerSpecInput と同じ形の、対戦の spec の素の値
type GameRuleMatchSpecInput struct {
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

type GameRuleHandler struct {
	store      domain.EventStore
	identifier domain.Identifier[gamerule.ID]
	now        func() time.Time
}

func NewGameRuleHandler(store domain.EventStore, identifier domain.Identifier[gamerule.ID], now func() time.Time) *GameRuleHandler {
	return &GameRuleHandler{store: store, identifier: identifier, now: now}
}

// 操作の結果は、公開 ID と新しい revision だけにする（内容は返さない。画面は詳細を読み直し、その revision を持つ）
type ChangedGameRule struct {
	ID       uuid.UUID
	Revision int64
}

// 入力は名前だけで、spec は既定の値で始める（2026-12-12 オーナー。core#223）。入力の誤りは input.Errors、
// 名前が使われていれば ErrGameRuleNameAlreadyInUse。revision は保存した最後のイベント（名前の登録）の位置
func (c *GameRuleHandler) Register(ctx context.Context, nameValue string) (ChangedGameRule, error) {
	name, err := newGameRuleName(nameValue)
	if err != nil {
		return ChangedGameRule{}, err
	}
	registered, err := c.register(ctx, name)
	if errors.Is(err, gamerule.ErrGameRuleNameAlreadyRegistered) || errors.Is(err, domain.ErrConflict) {
		// 同じ名前の登録が同時に来て先を越されたのも、名前が使われていたのと同じ
		return ChangedGameRule{}, ErrGameRuleNameAlreadyInUse
	}
	return registered, err
}

// 登録は ID の発行と保存を同じ取引にするので、衝突のやり直しを取引の外で囲む。名前のタグで衝突したら、ID を発行し直して判断し直す
// （読み直せば名前が使われていると分かる）。理由は GrantDeckHandler.Register と同じ
func (c *GameRuleHandler) register(ctx context.Context, name gamerule.Name) (ChangedGameRule, error) {
	return boundary.RetryOnConflict(ctx, func() (ChangedGameRule, error) {
		// 発行した ID とイベントを同じ取引で確定する（登録できなければ、ID も残さない）
		return rdb.Transact(ctx, func(ctx context.Context) (ChangedGameRule, error) {
			gameRuleID, publicID, err := c.identifier.Issue(ctx)
			if err != nil {
				return ChangedGameRule{}, err
			}
			saved, err := boundary.ExecuteOnce(
				ctx, c.store, gamerule.GameRuleRegisterBoundary(gameRuleID, name),
				func(state gamerule.GameRuleRegisterState) ([]domain.Event, error) {
					return gamerule.DecideGameRuleRegister(state, gamerule.GameRuleRegisterCommand{
						GameRuleID: gameRuleID,
						PublicID:   publicID,
						Name:       name,
					}, c.now())
				},
			)
			if err != nil {
				return ChangedGameRule{}, err
			}
			return ChangedGameRule{ID: publicID, Revision: saved[len(saved)-1].Position}, nil
		})
	})
}

// 起動時に呼ぶ。ルールを一度も登録していないときだけ、既定の名前で登録し、登録したかを返す。
// 判断は GameRuleLifecycleTag の種類だけで読む。値を決めずに読むのは、この起動時の 1 回だけ（README の「境界の決め方」）
func (c *GameRuleHandler) RegisterInitial(ctx context.Context) (bool, error) {
	registered, err := c.store.HasTagType(ctx, gamerule.GameRuleLifecycleTagType())
	if err != nil || registered {
		return false, err
	}
	name, err := gamerule.NewName(domain.DefaultName)
	if err != nil {
		return false, err
	}
	if _, err := c.register(ctx, name); err != nil {
		// 同じ設定の複数台が同時に起動して先を越された。同じ名前のタグを取り合うので、後の台は衝突するか、名簿に載った名前を見る
		if errors.Is(err, gamerule.ErrGameRuleNameAlreadyRegistered) || errors.Is(err, domain.ErrConflict) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// 変える操作は、どれも revision が画面で見た時点。無ければ ErrGameRuleNotFound、その時点より後に同じ spec が変わっていれば
// ErrRevisionConflict。spec ごとに境界を分けるので、ほかの spec の変更とは衝突しない

// 値ごとの下限の誤りは input.Errors
func (c *GameRuleHandler) ChangePlayerSpec(
	ctx context.Context, id uuid.UUID, revision int64, values GameRulePlayerSpecInput,
) (ChangedGameRule, error) {
	spec, err := newGameRulePlayerSpec(values)
	if err != nil {
		return ChangedGameRule{}, err
	}
	operatorID, gameRuleID, err := c.prepare(ctx, id)
	if err != nil {
		return ChangedGameRule{}, err
	}
	next, err := boundary.ExecuteSince(
		ctx, c.store, gamerule.GameRuleChangePlayerSpecBoundary(gameRuleID), revision,
		func(state gamerule.GameRuleChangePlayerSpecState) ([]domain.Event, error) {
			return gamerule.DecideGameRuleChangePlayerSpec(state, gamerule.GameRuleChangePlayerSpecCommand{
				GameRuleID:          gameRuleID,
				Spec:                spec,
				ChangedByOperatorID: operatorID,
			}, c.now())
		},
	)
	if err != nil {
		return ChangedGameRule{}, gameRuleChangeError(err)
	}
	return ChangedGameRule{ID: id, Revision: next}, nil
}

// 値ごとの下限と、項目をまたぐ決まりの誤りは input.Errors（newGameRuleMatchSpec の 2 段）
func (c *GameRuleHandler) ChangeMatchSpec(
	ctx context.Context, id uuid.UUID, revision int64, values GameRuleMatchSpecInput,
) (ChangedGameRule, error) {
	spec, err := newGameRuleMatchSpec(values)
	if err != nil {
		return ChangedGameRule{}, err
	}
	operatorID, gameRuleID, err := c.prepare(ctx, id)
	if err != nil {
		return ChangedGameRule{}, err
	}
	next, err := boundary.ExecuteSince(
		ctx, c.store, gamerule.GameRuleChangeMatchSpecBoundary(gameRuleID), revision,
		func(state gamerule.GameRuleChangeMatchSpecState) ([]domain.Event, error) {
			return gamerule.DecideGameRuleChangeMatchSpec(state, gamerule.GameRuleChangeMatchSpecCommand{
				GameRuleID:          gameRuleID,
				Spec:                spec,
				ChangedByOperatorID: operatorID,
			}, c.now())
		},
	)
	if err != nil {
		return ChangedGameRule{}, gameRuleChangeError(err)
	}
	return ChangedGameRule{ID: id, Revision: next}, nil
}

// コマンドが確かめに使うルールの読み方。どのルールを読むかを決めるまで、名前「デフォルト」のルールの対戦の spec を使う（core#223 の決定 F）
type GetGameRuleFunc func(ctx context.Context) (gamerule.MatchSpec, error)

// 名前「デフォルト」のルールの対戦の spec を、名簿の名前のタグと spec のタグで読む。read model を読まないのは、投影が遅れている間に
// 古い値で判断しないため。読むだけで、使う側の Save の条件には入れない（ルールの変更とデッキの操作を衝突させないため）。
// 起動時に登録するので、無ければ ErrDefaultGameRuleNotFound（起動の順のコードの誤り）
func (c *GameRuleHandler) GetDefault(ctx context.Context) (gamerule.MatchSpec, error) {
	name, err := gamerule.NewName(domain.DefaultName)
	if err != nil {
		return gamerule.MatchSpec{}, err
	}
	// 保存しない読み出しなので境界（domain.Boundary）を作らず、タグで読んで Evolve だけを当てる
	// （読むタグは保存のときに確かめるタグで、ここで使うと意味がずれるため）。
	// 名前から ID を引いてから spec を読むので、読みは 2 回に分かれる
	nameLoaded, err := c.store.Load(ctx, gamerule.GameRuleNameTag(name))
	if err != nil {
		return gamerule.MatchSpec{}, err
	}
	nameUser, err := gamerule.EvolveGameRuleNameUser(name, nameLoaded)
	if err != nil {
		return gamerule.MatchSpec{}, err
	}
	if !nameUser.Used {
		return gamerule.MatchSpec{}, ErrDefaultGameRuleNotFound
	}
	specLoaded, err := c.store.Load(ctx, gamerule.GameRuleMatchSpecTag(nameUser.GameRuleID))
	if err != nil {
		return gamerule.MatchSpec{}, err
	}
	state, err := gamerule.EvolveGameRuleMatchSpecRead(nameUser.GameRuleID, specLoaded)
	if errors.Is(err, gamerule.ErrGameRuleNotFound) {
		return gamerule.MatchSpec{}, ErrDefaultGameRuleNotFound
	}
	if err != nil {
		return gamerule.MatchSpec{}, err
	}
	return state.Spec, nil
}

// 変える操作に共通の前処理（操作した人と、公開 ID の内部 ID）。各メソッドが boundary.ExecuteSince を直接呼ぶ理由は GrantDeckHandler.prepare と同じ
func (c *GameRuleHandler) prepare(ctx context.Context, publicID uuid.UUID) (operator.ID, gamerule.ID, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return 0, 0, ErrNotOperator
	}
	gameRuleID, err := c.resolve(ctx, publicID)
	if err != nil {
		return 0, 0, err
	}
	return operatorID, gameRuleID, nil
}

func (c *GameRuleHandler) resolve(ctx context.Context, publicID uuid.UUID) (gamerule.ID, error) {
	gameRuleID, err := c.identifier.Resolve(ctx, publicID)
	if errors.Is(err, domain.ErrEntityNotFound) {
		return 0, ErrGameRuleNotFound
	}
	return gameRuleID, err
}

func gameRuleChangeError(err error) error {
	if errors.Is(err, gamerule.ErrGameRuleNotFound) {
		return ErrGameRuleNotFound
	}
	return err
}

func newGameRuleName(value string) (gamerule.Name, error) {
	name, err := gamerule.NewName(value)
	switch {
	case errors.Is(err, gamerule.ErrNameEmpty):
		return "", input.Errors{&input.Required{Field: "name"}}
	case errors.Is(err, gamerule.ErrNameTooLong):
		return "", input.Errors{&input.TooLong{Field: "name", Max: gamerule.MaxNameLength}}
	}
	return name, err
}

func newGameRulePlayerSpec(values GameRulePlayerSpecInput) (gamerule.PlayerSpec, error) {
	v := gameRuleValueBuilder{}
	maxDecks := buildValue(&v, "maxDecks", values.MaxDecks, player.NewMaxDecks)
	maxAvatars := buildValue(&v, "maxAvatars", values.MaxAvatars, player.NewMaxAvatars)
	if len(v.invalid) > 0 {
		return gamerule.PlayerSpec{}, v.invalid
	}
	return gamerule.PlayerSpec{MaxDecks: maxDecks, MaxAvatars: maxAvatars}, nil
}

// 1 段目で値ごとの下限と一覧の空を確かめ、満たしたときだけ 2 段目で項目をまたぐ決まりを確かめる（前の段の誤りがあると、またぐ決まりの誤りが意味を持たないため）
func newGameRuleMatchSpec(values GameRuleMatchSpecInput) (gamerule.MatchSpec, error) {
	v := gameRuleValueBuilder{}
	spec := gamerule.MatchSpec{
		TotalCardCount:                   buildValue(&v, "totalCardCount", values.TotalCardCount, card.NewDeckTotalCount),
		MaxCardDuplicates:                buildValue(&v, "maxCardDuplicates", values.MaxCardDuplicates, card.NewMaxDeckQuantity),
		MinPlayers:                       buildValue(&v, "minPlayers", values.MinPlayers, gamerule.NewMinPlayers),
		MaxPlayers:                       buildValue(&v, "maxPlayers", values.MaxPlayers, gamerule.NewMaxPlayers),
		MaxHandCards:                     buildValue(&v, "maxHandCards", values.MaxHandCards, gamerule.NewMaxHandCards),
		StartingHandCards:                buildValue(&v, "startingHandCards", values.StartingHandCards, gamerule.NewStartingHandCards),
		RewardCardsByRank:                buildList(&v, "rewardCardsByRank", values.RewardCardsByRank, gamerule.NewRewardCardsByRank),
		LandLevelMultipliers:             buildList(&v, "landLevelMultipliers", values.LandLevelMultipliers, gamerule.NewLandLevelMultipliers),
		ChainMultipliers:                 buildList(&v, "chainMultipliers", values.ChainMultipliers, gamerule.NewChainMultipliers),
		TollPercentage:                   buildValue(&v, "tollPercentage", values.TollPercentage, gamerule.NewTollPercentage),
		RelinquishPercentage:             buildValue(&v, "relinquishPercentage", values.RelinquishPercentage, gamerule.NewRelinquishPercentage),
		TerrainBonusPerLevel:             buildValue(&v, "terrainBonusPerLevel", values.TerrainBonusPerLevel, gamerule.NewTerrainBonusPerLevel),
		AdjacentTerritoryBonus:           buildValue(&v, "adjacentTerritoryBonus", values.AdjacentTerritoryBonus, gamerule.NewAdjacentTerritoryBonus),
		LapHitPointsRecovery:             buildValue(&v, "lapHitPointsRecovery", values.LapHitPointsRecovery, gamerule.NewLapHitPointsRecovery),
		LandElementChangeMultiplier:      buildValue(&v, "landElementChangeMultiplier", values.LandElementChangeMultiplier, gamerule.NewLandElementChangeMultiplier),
		MultiLandElementChangeMultiplier: buildValue(&v, "multiLandElementChangeMultiplier", values.MultiLandElementChangeMultiplier, gamerule.NewLandElementChangeMultiplier),
	}
	if len(v.invalid) > 0 {
		return gamerule.MatchSpec{}, v.invalid
	}
	built, err := gamerule.NewMatchSpec(spec)
	if err == nil {
		return built, nil
	}
	invalid := input.Errors{}
	if errors.Is(err, gamerule.ErrMaxPlayersBelowMinPlayers) {
		invalid = append(invalid, &input.LessThan{Field: "maxPlayers", Than: "minPlayers"})
	}
	if errors.Is(err, gamerule.ErrStartingHandCardsAboveMaxHandCards) {
		invalid = append(invalid, &input.GreaterThan{Field: "startingHandCards", Than: "maxHandCards"})
	}
	if errors.Is(err, gamerule.ErrStartingHandCardsAboveDeckTotalCount) {
		invalid = append(invalid, &input.GreaterThan{Field: "startingHandCards", Than: "totalCardCount"})
	}
	// 一覧の空は 1 段目で止めているので、ここに来るのはまたぐ決まりだけ。ほかが残るのはコードの誤り
	if len(invalid) == 0 {
		return gamerule.MatchSpec{}, fmt.Errorf("command: unexpected game rule error: %w", err)
	}
	return gamerule.MatchSpec{}, invalid
}

// 値ごとの誤りを集める。値の生成関数はどれも「1 以上」だけを確かめるので、誤りは下限 1 の TooSmall に写す
type gameRuleValueBuilder struct {
	invalid input.Errors
}

func buildValue[T any](b *gameRuleValueBuilder, field string, value int, newValue func(int) (T, error)) T {
	built, err := newValue(value)
	if err != nil {
		b.invalid = append(b.invalid, &input.TooSmall{Field: field, Min: 1})
	}
	return built
}

// 空の一覧は Required、下限を満たさない要素は番号つきの項目（例 chainMultipliers.0）の TooSmall。
// 要素ごとに 1 つだけの一覧として生成関数に通すのは、要素の決まりをここに書き写さないため
func buildList[T any](b *gameRuleValueBuilder, field string, values []int, newList func(...int) (T, error)) T {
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
