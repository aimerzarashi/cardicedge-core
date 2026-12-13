package command

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/element"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/authentication"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/command/boundary"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/input"
)

type BoardHandler struct {
	store      domain.EventStore
	identifier domain.Identifier[board.ID]
	getRules   GetStudioRuleFunc
	now        func() time.Time
}

func NewBoardHandler(store domain.EventStore, identifier domain.Identifier[board.ID], getRules GetStudioRuleFunc, now func() time.Time) *BoardHandler {
	return &BoardHandler{store: store, identifier: identifier, getRules: getRules, now: now}
}

// 操作の結果は、公開 ID と新しい revision だけにする（内容は返さない。画面は詳細を読み直し、その revision を持つ）
type ChangedBoard struct {
	ID       uuid.UUID
	Revision int64
}

// x が列、y が行（0 始まり）。マスの座標・つながりの端の入力と、公開できないマスの出力の両方に使う
type BoardPosition struct {
	X int
	Y int
}

func NewBoardPosition(x, y int) BoardPosition {
	return BoardPosition{X: x, Y: y}
}

// kind は domain のマスの種類（land・base・checkpoint・warp・bridge・sanctuary・shrine・prophecy_shop・card_shop。GraphQL の @oneOf で書いた項目に対応する）、element は fire・earth・water・wind・neutral・multi。
// element は土地のときだけ指定し、土地以外は空。この組み合わせは GraphQL の入力の形で守られるため、
// 守られていなければ（kind・element が不明、土地に無い、土地以外にある）入力の誤りにせず内部のエラーにする。
// 種類ごとの型に分けないのは、ドメインの Tile（種類と属性）に写す形を 1 つにし、誤りのパスの組み立てもこの形から行うため
type BoardTileInput struct {
	X       int
	Y       int
	Kind    string
	Element string
}

type BoardConnectionInput struct {
	A BoardPosition
	B BoardPosition
}

// 転送円どうし・橋どうしの対。端の種類は、置いたマスの種類で決まる
type BoardPairInput struct {
	A BoardPosition
	B BoardPosition
}

// 変えた後のレイアウトの全体。前との差分は Decide が作る
type BoardLayoutInput struct {
	Width       int
	Height      int
	Tiles       []BoardTileInput
	Connections []BoardConnectionInput
	Pairs       []BoardPairInput
}

// 変えた後の既定のルールの全体。決まりは board.NewDefaultRules の 1 か所にあり、違反は入力の項目のパスに写す
type BoardDefaultRulesInput struct {
	TargetMagic          int
	StartingMagic        int
	LapBonus             int
	CheckpointBonus      int
	RoundLimit           int
	DiceMin              int
	DiceMax              int
	BaseLandValue        int
	LapBonusPerTerritory int
}

func NewBoardDefaultRulesInput(targetMagic, startingMagic, lapBonus, checkpointBonus, roundLimit, diceMin, diceMax, baseLandValue, lapBonusPerTerritory int) BoardDefaultRulesInput {
	return BoardDefaultRulesInput{
		TargetMagic: targetMagic, StartingMagic: startingMagic, LapBonus: lapBonus, CheckpointBonus: checkpointBonus,
		RoundLimit: roundLimit, DiceMin: diceMin, DiceMax: diceMax, BaseLandValue: baseLandValue, LapBonusPerTerritory: lapBonusPerTerritory,
	}
}

// 公開できない理由の種類。read model の publish_problems と同じ種類（domain の board.PublishProblemKind の値）
type BoardPublishProblemKind string

const (
	BoardPublishProblemBaseCount        BoardPublishProblemKind = "base_count"
	BoardPublishProblemNoCheckpoint     BoardPublishProblemKind = "no_checkpoint"
	BoardPublishProblemUnreachableTiles BoardPublishProblemKind = "unreachable_tiles"
	BoardPublishProblemUnpairedTiles    BoardPublishProblemKind = "unpaired_tiles"
)

// 公開できない理由 1 つ。Positions は関わるマスの座標（無ければ空）
type BoardPublishProblem struct {
	Kind      BoardPublishProblemKind
	Positions []BoardPosition
}

// 空のボード（準備中。四角形でマスもつながりも無い。大きさは 8×8 を「デフォルト」の studio_rules の範囲に収めた値）を作る。
// 操作した人は context のオペレーター。入力の誤りは input.Errors、使われている名前（状態によらず、すべてのボードの中で）なら
// ErrBoardNameAlreadyInUse。revision は保存した最後のイベント（名前の登録）の位置
func (c *BoardHandler) Register(ctx context.Context, nameValue string) (ChangedBoard, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return ChangedBoard{}, ErrNotOperator
	}
	name, invalid := newBoardName("name", nameValue)
	if invalid != nil {
		return ChangedBoard{}, input.Errors{invalid}
	}
	rules, err := c.getRules(ctx)
	if err != nil {
		return ChangedBoard{}, err
	}
	// 名前のタグで衝突したら読み直して判断し直す（理由は CardHandler.register と同じ）
	registered, err := boundary.RetryOnConflict(ctx, func() (ChangedBoard, error) {
		return c.registerOnce(ctx, operatorID, name, rules.Size)
	})
	if errors.Is(err, board.ErrNameAlreadyRegistered) {
		return ChangedBoard{}, ErrBoardNameAlreadyInUse
	}
	return registered, err
}

func (c *BoardHandler) registerOnce(ctx context.Context, operatorID operator.ID, name board.Name, sizeRange board.SizeRange) (ChangedBoard, error) {
	// 取引の外で読む理由は OperatorHandler.register と同じ。持ち主のタグは読まない（これから発行する ID なので、イベントは無い）
	loaded, err := c.store.Load(ctx, board.BoardNameTag(name))
	if err != nil {
		return ChangedBoard{}, err
	}
	now := c.now()
	// 発行した ID とイベントを同じ取引で確定する（登録できなければ、ID も残さない）
	return rdb.Transact(ctx, func(ctx context.Context) (ChangedBoard, error) {
		boardID, publicID, err := c.identifier.Issue(ctx)
		if err != nil {
			return ChangedBoard{}, err
		}
		nameState, err := board.EvolveBoardName(boardID, name, loaded)
		if err != nil {
			return ChangedBoard{}, err
		}
		boardState := board.BoardInitialState(boardID)
		registered, err := board.DecideBoardRegister(boardState, board.BoardRegisterCommand{PublicID: publicID, Rules: sizeRange, RegisteredByOperatorID: operatorID}, now)
		if err != nil {
			return ChangedBoard{}, err
		}
		nameRegistered, err := board.DecideBoardNameRegister(nameState, board.BoardNameRegisterCommand{BoardID: boardID, Name: name}, now)
		if err != nil {
			return ChangedBoard{}, err
		}
		versions, err := domain.MergeVersions(boardState, nameState)
		if err != nil {
			return ChangedBoard{}, err
		}
		saved, err := c.store.Save(ctx, domain.SaveCondition{Write: versions}, append(registered, nameRegistered...))
		if err != nil {
			return ChangedBoard{}, err
		}
		return ChangedBoard{ID: publicID, Revision: saved[len(saved)-1].Position}, nil
	})
}

// 変える・消す操作は、どれも revision が画面で見た時点。無い・削除したなら ErrBoardNotFound、その時点より後に、操作が読む境界で
// このボードが変わっていれば ErrRevisionConflict。変わらない操作（同じ名前等）は revision を進めない。
// 名前・レイアウト・既定のルールは状態によらず変えられる（core#226 の決定 D。ライフサイクルの状態はほかと依存させない）

// 名前を変える。入力の誤りは input.Errors、ほかのボードが使っている名前は ErrBoardNameAlreadyInUse。
// 書くのは名簿のタグだけなので、レイアウト・既定のルール・状態の変更とは衝突しない
func (c *BoardHandler) Rename(ctx context.Context, id uuid.UUID, revision int64, nameValue string) (ChangedBoard, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return ChangedBoard{}, ErrNotOperator
	}
	name, invalid := newBoardName("name", nameValue)
	if invalid != nil {
		return ChangedBoard{}, input.Errors{invalid}
	}
	boardID, err := c.resolve(ctx, id)
	if err != nil {
		return ChangedBoard{}, err
	}
	next, err := boundary.Change(ctx, c.store, boundary.BoardName(boardID, name), revision, func(state board.BoardNameState) ([]domain.Event, error) {
		return board.DecideBoardNameChange(state, board.BoardNameChangeCommand{BoardID: boardID, Name: name, ChangedByOperatorID: operatorID}, c.now())
	})
	if err != nil {
		return ChangedBoard{}, boardError(err)
	}
	return ChangedBoard{ID: id, Revision: next}, nil
}

// 変えた後のレイアウトの全体を受け取る。入力の誤りは input.Errors（項目は newLayout）。
// 幅・高さの範囲は「デフォルト」の studio_rules のボードの spec で、書く側で読むが Save の条件には入れない（core#226 の決定 F）
func (c *BoardHandler) ChangeLayout(ctx context.Context, id uuid.UUID, revision int64, layoutInput BoardLayoutInput) (ChangedBoard, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return ChangedBoard{}, ErrNotOperator
	}
	rules, err := c.getRules(ctx)
	if err != nil {
		return ChangedBoard{}, err
	}
	layout, err := newLayout(rules.Size, layoutInput)
	if err != nil {
		return ChangedBoard{}, err
	}
	boardID, err := c.resolve(ctx, id)
	if err != nil {
		return ChangedBoard{}, err
	}
	next, err := boundary.Change(ctx, c.store, boundary.BoardLayout(boardID), revision, func(state board.BoardLayout) ([]domain.Event, error) {
		return board.DecideBoardChangeLayout(state, board.BoardChangeLayoutCommand{Layout: layout, ChangedByOperatorID: operatorID}, c.now())
	})
	if err != nil {
		return ChangedBoard{}, boardError(err)
	}
	return ChangedBoard{ID: id, Revision: next}, nil
}

// 保存せずに、このレイアウトが公開の条件を満たすかを調べる。ボードを指さず、イベントも作らず、revision も使わない。
// 入力の誤りは ChangeLayout と同じ input.Errors（同じ newLayout を通す）。誤りが無ければ、公開できない理由の一覧（空なら満たす）。
// 公開の操作はこの条件を確かめない（core#226 の決定 E。条件を確かめる場所はマイルストーンの後半で決め直す）。
// コマンド（Handler）に置いたのは、レイアウトの組み立てと入力の項目のパスへの写し方（newLayout）を保存と共有し、決まりを 2 か所に書かないため
func (c *BoardHandler) CheckLayout(ctx context.Context, layoutInput BoardLayoutInput) ([]BoardPublishProblem, error) {
	if _, ok := authentication.Operator(ctx); !ok {
		return nil, ErrNotOperator
	}
	rules, err := c.getRules(ctx)
	if err != nil {
		return nil, err
	}
	layout, err := newLayout(rules.Size, layoutInput)
	if err != nil {
		return nil, err
	}
	return boardPublishProblems(layout.Readiness()), nil
}

// 既定のルールの全体を変える。入力の誤りは input.Errors（項目は newBoardDefaultRules）。同じ値なら変えずに成功する
func (c *BoardHandler) ChangeDefaultRules(ctx context.Context, id uuid.UUID, revision int64, rulesInput BoardDefaultRulesInput) (ChangedBoard, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return ChangedBoard{}, ErrNotOperator
	}
	defaultRules, err := newBoardDefaultRules(rulesInput)
	if err != nil {
		return ChangedBoard{}, err
	}
	boardID, err := c.resolve(ctx, id)
	if err != nil {
		return ChangedBoard{}, err
	}
	next, err := boundary.Change(ctx, c.store, boundary.BoardDefaultRules(boardID), revision, func(state board.BoardDefaultRules) ([]domain.Event, error) {
		return board.DecideBoardChangeDefaultRules(state, board.BoardChangeDefaultRulesCommand{DefaultRules: defaultRules, ChangedByOperatorID: operatorID}, c.now())
	})
	if err != nil {
		return ChangedBoard{}, boardError(err)
	}
	return ChangedBoard{ID: id, Revision: next}, nil
}

// 公開中にする（使用不可からの公開し直しも）。レイアウトは見ない（core#226 の決定 E）。すでに公開中なら変えずに成功する
func (c *BoardHandler) Publish(ctx context.Context, id uuid.UUID, revision int64) (ChangedBoard, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return ChangedBoard{}, ErrNotOperator
	}
	return c.changeLifecycle(ctx, id, revision, func(state board.BoardLifecycle) ([]domain.Event, error) {
		return board.DecideBoardPublish(state, board.BoardPublishCommand{PublishedByOperatorID: operatorID}, c.now())
	})
}

// 使用不可にする。すでに使用不可なら変えずに成功する。準備中なら ErrInvalidBoardStatusTransition
func (c *BoardHandler) Retire(ctx context.Context, id uuid.UUID, revision int64) (ChangedBoard, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return ChangedBoard{}, ErrNotOperator
	}
	return c.changeLifecycle(ctx, id, revision, func(state board.BoardLifecycle) ([]domain.Event, error) {
		return board.DecideBoardRetire(state, board.BoardRetireCommand{RetiredByOperatorID: operatorID}, c.now())
	})
}

// 準備中のものだけ消せる（公開したものはスターターセット等から使われうるため）。準備中でなければ ErrBoardNotDraft。
// 名前も手放す（後でほかのボードが使える）。識別子の行は残す（イベントが ID を指し続けるため。core#223 の決定 E）
func (c *BoardHandler) Delete(ctx context.Context, id uuid.UUID, revision int64) error {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return ErrNotOperator
	}
	boardID, err := c.resolve(ctx, id)
	if err != nil {
		return err
	}
	_, err = boundary.RetryOnConflict(ctx, func() (struct{}, error) {
		return struct{}{}, c.deleteOnce(ctx, boardID, revision, operatorID)
	})
	// 上限まで衝突し続けたのは、先に変えられたのと同じに扱う（boundary.Change と同じ）
	if errors.Is(err, domain.ErrConflict) {
		return ErrRevisionConflict
	}
	return boardError(err)
}

// レイアウト・既定のルール・ライフサイクルの状態・名簿の持ち主の 4 つの境界を 1 回で読み、どれかが画面の見た時点より後に変わっていれば断る
// （書き方の理由は NPCDeckHandler.deleteOnce と同じ）
func (c *BoardHandler) deleteOnce(ctx context.Context, boardID board.ID, revision int64, operatorID operator.ID) error {
	loaded, err := c.store.Load(ctx,
		board.BoardLayoutSpecTag(boardID), board.BoardDefaultRulesSpecTag(boardID), board.BoardLifecycleTag(boardID), board.BoardNameOwnerTag(boardID),
	)
	if err != nil {
		return err
	}
	layoutState, err := board.EvolveBoardLayout(board.BoardLayoutInitialState(boardID), loaded)
	if err != nil {
		return err
	}
	layout, ok := layoutState.(board.BoardLayout)
	if !ok {
		return board.ErrBoardNotFound
	}
	rulesState, err := board.EvolveBoardDefaultRules(board.BoardDefaultRulesInitialState(boardID), loaded)
	if err != nil {
		return err
	}
	defaultRules, ok := rulesState.(board.BoardDefaultRules)
	if !ok {
		return board.ErrBoardNotFound
	}
	lifecycleState, err := board.EvolveBoardLifecycle(board.BoardLifecycleInitialState(boardID), loaded)
	if err != nil {
		return err
	}
	lifecycle, ok := lifecycleState.(board.BoardLifecycle)
	if !ok {
		return board.ErrBoardNotFound
	}
	nameState, err := board.EvolveBoardNameOwner(boardID, loaded)
	if err != nil {
		return err
	}
	if layout.Position > revision || defaultRules.Position > revision || lifecycle.Position > revision || nameState.Position > revision {
		return ErrRevisionConflict
	}
	events, err := board.DecideBoardDelete(layout, defaultRules, lifecycle, nameState, board.BoardDeleteCommand{DeletedByOperatorID: operatorID}, c.now())
	if err != nil {
		return err
	}
	versions, err := domain.MergeVersions(layout, defaultRules, lifecycle, nameState)
	if err != nil {
		return err
	}
	_, err = c.store.Save(ctx, domain.SaveCondition{Write: versions}, events)
	return err
}

func (c *BoardHandler) changeLifecycle(ctx context.Context, publicID uuid.UUID, revision int64, decide func(state board.BoardLifecycle) ([]domain.Event, error)) (ChangedBoard, error) {
	boardID, err := c.resolve(ctx, publicID)
	if err != nil {
		return ChangedBoard{}, err
	}
	next, err := boundary.Change(ctx, c.store, boundary.BoardLifecycle(boardID), revision, decide)
	if err != nil {
		return ChangedBoard{}, boardError(err)
	}
	return ChangedBoard{ID: publicID, Revision: next}, nil
}

func (c *BoardHandler) resolve(ctx context.Context, publicID uuid.UUID) (board.ID, error) {
	boardID, err := c.identifier.Resolve(ctx, publicID)
	if errors.Is(err, domain.ErrEntityNotFound) {
		return 0, ErrBoardNotFound
	}
	return boardID, err
}

// presentation 層にドメインのエラーを見せないため、application 層のエラーに変える
func boardError(err error) error {
	switch {
	case errors.Is(err, board.ErrBoardNotFound):
		return ErrBoardNotFound
	case errors.Is(err, board.ErrNameAlreadyRegistered):
		return ErrBoardNameAlreadyInUse
	case errors.Is(err, board.ErrNotDraft):
		return ErrBoardNotDraft
	case errors.Is(err, board.ErrInvalidStatusTransition):
		return ErrInvalidBoardStatusTransition
	default:
		return err
	}
}

// 入力の誤りでなければ input.Error は nil
func newBoardName(field, value string) (board.Name, input.Error) {
	name, err := board.NewName(value)
	switch {
	case errors.Is(err, board.ErrNameEmpty):
		return "", &input.Required{Field: field}
	case errors.Is(err, board.ErrNameTooLong):
		return "", &input.TooLong{Field: field, Max: board.MaxNameLength}
	case err != nil:
		return "", &input.InvalidFormat{Field: field}
	}
	return name, nil
}

// 幅・高さ → 座標の形 → ValidateLayout の順に確かめ、同じ段階の誤りはまとめて input.Errors で返す。レイアウトの決まりは
// ValidateLayout の 1 か所にあり、ここはその違反を入力の項目のパスに写すだけ。幅・高さの範囲は studio_rules のボードの spec
func newLayout(sizeRange board.SizeRange, layoutInput BoardLayoutInput) (board.Layout, error) {
	invalid := input.Errors{}
	width, err := board.NewWidth(layoutInput.Width, sizeRange)
	switch {
	case errors.Is(err, board.ErrSizeOutOfRange):
		invalid = append(invalid, &input.OutOfRange{Field: "width", Min: sizeRange.MinSize.Int(), Max: sizeRange.MaxSize.Int()})
	case err != nil:
		return board.Layout{}, err
	}
	height, err := board.NewHeight(layoutInput.Height, sizeRange)
	switch {
	case errors.Is(err, board.ErrSizeOutOfRange):
		invalid = append(invalid, &input.OutOfRange{Field: "height", Min: sizeRange.MinSize.Int(), Max: sizeRange.MaxSize.Int()})
	case err != nil:
		return board.Layout{}, err
	}
	if len(invalid) > 0 {
		return board.Layout{}, invalid
	}
	size := board.Size{Width: width, Height: height}

	// 前の段階を満たさなければ次は確かめない（負の座標は board.X・Y にできず ValidateLayout に渡せないため）。誤りは段階で直すのに
	// 要る情報だけを持つ（座標の形の誤りは下限だけ。盤の大きさや、その位置のマスの有無は次の段階のことなので持たせない）
	tiles := make([]board.Tile, len(layoutInput.Tiles))
	for i, tile := range layoutInput.Tiles {
		kind, err := board.NewTileKind(tile.Kind)
		if err != nil {
			return board.Layout{}, err
		}
		tileElement, err := optionalTileElement(tile.Element)
		if err != nil {
			return board.Layout{}, err
		}
		kindField := fmt.Sprintf("tiles.%d.%s", i, tileInputField(tile.Kind))
		position, errs := newPosition(kindField, tile.X, tile.Y)
		invalid = append(invalid, errs...)
		tiles[i] = board.Tile{Position: position, Kind: kind, Element: tileElement}
	}
	connections := make([]board.Connection, len(layoutInput.Connections))
	for i, connection := range layoutInput.Connections {
		a, aErrs := newPosition(fmt.Sprintf("connections.%d.a", i), connection.A.X, connection.A.Y)
		b, bErrs := newPosition(fmt.Sprintf("connections.%d.b", i), connection.B.X, connection.B.Y)
		invalid = append(append(invalid, aErrs...), bErrs...)
		connections[i] = board.NewConnection(a, b)
	}
	pairs := make([]board.Pair, len(layoutInput.Pairs))
	for i, pair := range layoutInput.Pairs {
		a, aErrs := newPosition(fmt.Sprintf("pairs.%d.a", i), pair.A.X, pair.A.Y)
		b, bErrs := newPosition(fmt.Sprintf("pairs.%d.b", i), pair.B.X, pair.B.Y)
		invalid = append(append(invalid, aErrs...), bErrs...)
		pairs[i] = board.NewPair(a, b)
	}
	if len(invalid) > 0 {
		return board.Layout{}, invalid
	}

	for _, violation := range board.ValidateLayout(size, tiles, connections, pairs) {
		converted, err := layoutViolationToInput(violation, size, layoutInput)
		if err != nil {
			return board.Layout{}, err
		}
		invalid = append(invalid, converted)
	}
	if len(invalid) > 0 {
		return board.Layout{}, invalid
	}
	// ValidateLayout が通ったのに失敗するならコードの誤りなので、入力の誤りにせず内部のエラーのまま返す
	return board.NewLayout(size, tiles, connections, pairs)
}

// 決まりは board.NewDefaultRules にあり、ここは違反を入力の項目のパスに写すだけ。誤りはまとめて input.Errors で返す
func newBoardDefaultRules(rulesInput BoardDefaultRulesInput) (board.DefaultRules, error) {
	defaultRules, err := board.NewDefaultRules(rulesInput.TargetMagic, rulesInput.StartingMagic, rulesInput.LapBonus, rulesInput.CheckpointBonus,
		rulesInput.RoundLimit, rulesInput.DiceMin, rulesInput.DiceMax, rulesInput.BaseLandValue, rulesInput.LapBonusPerTerritory)
	if err == nil {
		return defaultRules, nil
	}
	invalid := input.Errors{}
	if errors.Is(err, board.ErrTargetMagicTooSmall) {
		invalid = append(invalid, &input.TooSmall{Field: "targetMagic", Min: 1})
	}
	if errors.Is(err, board.ErrStartingMagicTooSmall) {
		invalid = append(invalid, &input.TooSmall{Field: "startingMagic", Min: 0})
	}
	if errors.Is(err, board.ErrLapBonusTooSmall) {
		invalid = append(invalid, &input.TooSmall{Field: "lapBonus", Min: 0})
	}
	if errors.Is(err, board.ErrCheckpointBonusTooSmall) {
		invalid = append(invalid, &input.TooSmall{Field: "checkpointBonus", Min: 0})
	}
	if errors.Is(err, board.ErrTargetMagicNotGreaterThanStartingMagic) {
		invalid = append(invalid, &input.NotGreaterThan{Field: "targetMagic", Than: "startingMagic"})
	}
	if errors.Is(err, board.ErrRoundLimitTooSmall) {
		invalid = append(invalid, &input.TooSmall{Field: "roundLimit", Min: 1})
	}
	if errors.Is(err, board.ErrDiceMinTooSmall) {
		invalid = append(invalid, &input.TooSmall{Field: "diceMin", Min: 1})
	}
	if errors.Is(err, board.ErrDiceMaxNotGreaterThanDiceMin) {
		invalid = append(invalid, &input.NotGreaterThan{Field: "diceMax", Than: "diceMin"})
	}
	if errors.Is(err, board.ErrBaseLandValueTooSmall) {
		invalid = append(invalid, &input.TooSmall{Field: "baseLandValue", Min: 1})
	}
	if errors.Is(err, board.ErrLapBonusPerTerritoryTooSmall) {
		invalid = append(invalid, &input.TooSmall{Field: "lapBonusPerTerritory", Min: 0})
	}
	if len(invalid) == 0 {
		// 理由を domain に足したのに、ここに写し方を足し忘れた（黙って通さない）
		return board.DefaultRules{}, err
	}
	return board.DefaultRules{}, invalid
}

func layoutViolationToInput(violation board.LayoutViolation, size board.Size, layoutInput BoardLayoutInput) (input.Error, error) {
	switch violation.Subject {
	case board.SubjectTile:
		field := fmt.Sprintf("tiles.%d", violation.Index)
		switch violation.Reason {
		case board.ReasonOutOfRange:
			// 座標は、書いた種類の項目（land・base・checkpoint・warp・prophecyShop 等）の中にある
			kindField := field + "." + tileInputField(layoutInput.Tiles[violation.Index].Kind)
			if violation.Part == board.PartX {
				return &input.OutOfRange{Field: kindField + ".x", Min: 0, Max: size.Width.Int() - 1}, nil
			}
			return &input.OutOfRange{Field: kindField + ".y", Min: 0, Max: size.Height.Int() - 1}, nil
		case board.ReasonDuplicatedTile:
			return &input.Duplicated{Field: field}, nil
		case board.ReasonElementRequired, board.ReasonElementNotAllowed:
			// 入力の形で起きないはずの違反（BoardTileInput の注釈）。入力の誤りにせず、コードの誤りとして返す
			return nil, fmt.Errorf("command: tile element violation that the input shape rules out: %+v", violation)
		}
	case board.SubjectConnection:
		field := fmt.Sprintf("connections.%d", violation.Index)
		switch violation.Reason {
		case board.ReasonTileNotFound:
			return &input.NotFound{Field: field + "." + string(inputEnd(violation.Part, layoutInput.Connections[violation.Index]))}, nil
		case board.ReasonNotAdjacent:
			return &input.NotAdjacent{Field: field}, nil
		case board.ReasonDuplicatedConnection:
			return &input.Duplicated{Field: field}, nil
		}
	case board.SubjectPair:
		field := fmt.Sprintf("pairs.%d", violation.Index)
		switch violation.Reason {
		case board.ReasonTileNotFound:
			return &input.NotFound{Field: field + "." + string(inputPairEnd(violation.Part, layoutInput.Pairs[violation.Index]))}, nil
		case board.ReasonNotPairableTile:
			return &input.NotPairable{Field: field + "." + string(inputPairEnd(violation.Part, layoutInput.Pairs[violation.Index]))}, nil
		case board.ReasonTileAlreadyPaired:
			return &input.Duplicated{Field: field + "." + string(inputPairEnd(violation.Part, layoutInput.Pairs[violation.Index]))}, nil
		case board.ReasonMixedPairKinds:
			return &input.PairKindMismatch{Field: field}, nil
		case board.ReasonPairedWithSelf:
			return &input.PairedWithSelf{Field: field}, nil
		case board.ReasonDuplicatedPair:
			return &input.Duplicated{Field: field}, nil
		}
	}
	// 理由を domain に足したのに、ここに写し方を足し忘れた（黙って別の誤りにしない）
	panic(fmt.Sprintf("unknown layout violation: %+v", violation))
}

func newPosition(field string, rawX, rawY int) (board.Position, input.Errors) {
	invalid := input.Errors{}
	x, err := board.NewX(rawX)
	if err != nil {
		invalid = append(invalid, &input.TooSmall{Field: field + ".x", Min: 0})
	}
	y, err := board.NewY(rawY)
	if err != nil {
		invalid = append(invalid, &input.TooSmall{Field: field + ".y", Min: 0})
	}
	return board.Position{X: x, Y: y}, invalid
}

// ValidateLayout の a・b は並べ方の小さい方が a にそろった後のもの。入力の a・b が入れ替わっていれば、入力の側に戻す
func inputEnd(part board.Part, connection BoardConnectionInput) board.Part {
	// 入力が確かめを通った後なので、座標は負でない
	a, _ := newPosition("", connection.A.X, connection.A.Y)
	b, _ := newPosition("", connection.B.X, connection.B.Y)
	if a.Compare(b) <= 0 {
		return part
	}
	if part == board.PartA {
		return board.PartB
	}
	return board.PartA
}

// つながりの inputEnd と同じ。対も並べ方の小さい方が a にそろった後の a・b を、入力の側に戻す
func inputPairEnd(part board.Part, pair BoardPairInput) board.Part {
	return inputEnd(part, BoardConnectionInput(pair))
}

// 入力の @oneOf の項目の名前。domain の種類の名前（スネークケース）と、GraphQL の項目の名前（キャメルケース）が違うものだけ変える
func tileInputField(kind string) string {
	switch kind {
	case string(board.TileKindProphecyShop):
		return "prophecyShop"
	case string(board.TileKindCardShop):
		return "cardShop"
	default:
		return kind
	}
}

func boardPublishProblems(readiness board.Readiness) []BoardPublishProblem {
	problems := readiness.Problems()
	result := make([]BoardPublishProblem, 0, len(problems))
	for _, problem := range problems {
		positions := make([]BoardPosition, 0, len(problem.Positions))
		for _, position := range problem.Positions {
			positions = append(positions, NewBoardPosition(position.X.Int(), position.Y.Int()))
		}
		result = append(result, BoardPublishProblem{Kind: BoardPublishProblemKind(problem.Kind), Positions: positions})
	}
	return result
}

// 土地でないマスには属性が無い（空）
func optionalTileElement(value string) (element.Land, error) {
	if value == "" {
		return "", nil
	}
	return element.NewLand(value)
}
