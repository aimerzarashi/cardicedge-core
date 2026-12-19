package command_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board/boardtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/studiorule"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/eventstore"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/identifier"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb/rdbtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/command"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/input"
)

func TestBoardHandler_RegisterMakesAnEmptyAvailableBoardUnderTheName(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	b := newBoardTest(t, ctx, 1, 32)
	name := uniqueCardName()

	registered, err := b.handler.Register(ctx, " "+name+" ")

	require.NoError(t, err)
	layout := b.loadLayout(t, ctx, registered.ID)
	require.Equal(t, boardtest.Size(t, 8, 8), layout.Layout.Size())
	require.Empty(t, layout.Layout.Tiles())
	require.Empty(t, layout.Layout.Connections())
	require.Equal(t, board.InitialDefaultRules(), b.loadDefaultRules(t, ctx, registered.ID).DefaultRules)
	require.Equal(t, master.PublishReference{Available: true}, b.loadReference(t, ctx, registered.ID))
	nameState := b.loadName(t, ctx, b.resolve(t, ctx, registered.ID), name)
	require.Equal(t, name, nameState.Current.String())
	require.Equal(t, nameState.Position, registered.Revision)
}

// 8×8 を、「デフォルト」の studio_rules の範囲の中に収める
func TestBoardHandler_RegisterClampsTheDefaultSizeIntoTheStudioRuleRange(t *testing.T) {
	tests := map[string]struct {
		minSize, maxSize int
		want             int
	}{
		"min_above_default": {minSize: 10, maxSize: 20, want: 10},
		"max_below_default": {minSize: 1, maxSize: 5, want: 5},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := operatorContext(t, rdbtest.Tx(t))
			b := newBoardTest(t, ctx, tt.minSize, tt.maxSize)

			registered, err := b.handler.Register(ctx, uniqueCardName())

			require.NoError(t, err)
			require.Equal(t, boardtest.Size(t, tt.want, tt.want), b.loadLayout(t, ctx, registered.ID).Layout.Size())
		})
	}
}

func TestBoardHandler_RegisterRejectsNameInUseAndInvalidName(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	b := newBoardTest(t, ctx, 1, 32)
	name := uniqueCardName()
	_, err := b.handler.Register(ctx, name)
	require.NoError(t, err)

	_, usedErr := b.handler.Register(ctx, strings.ToUpper(name))
	_, blankErr := b.handler.Register(ctx, " ")
	_, longErr := b.handler.Register(ctx, strings.Repeat("あ", board.MaxNameLength+1))

	require.ErrorIs(t, usedErr, command.ErrBoardNameAlreadyInUse)
	require.Equal(t, input.Errors{&input.Required{Field: "name"}}, blankErr)
	require.Equal(t, input.Errors{&input.TooLong{Field: "name", Max: board.MaxNameLength}}, longErr)
}

func TestBoardHandler_RejectsCallWithoutOperator(t *testing.T) {
	ctx := rdbtest.Tx(t)
	b := newBoardTest(t, ctx, 1, 32)

	_, registerErr := b.handler.Register(ctx, uniqueCardName())
	_, rulesErr := b.handler.ChangeDefaultRules(ctx, uuid.New(), 1, command.BoardDefaultRulesInput{TargetMagic: 5000})
	_, checkErr := b.handler.CheckLayout(ctx, publishableLayoutInput())

	require.ErrorIs(t, registerErr, command.ErrNotOperator)
	require.ErrorIs(t, rulesErr, command.ErrNotOperator)
	require.ErrorIs(t, checkErr, command.ErrNotOperator)
}

func TestBoardHandler_RenameReleasesThePreviousName(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	b := newBoardTest(t, ctx, 1, 32)
	previous, next := uniqueCardName(), uniqueCardName()
	registered, err := b.handler.Register(ctx, previous)
	require.NoError(t, err)

	renamed, err := b.handler.Rename(ctx, registered.ID, registered.Revision, next)
	require.NoError(t, err)
	_, reuseErr := b.handler.Register(ctx, previous)

	require.Greater(t, renamed.Revision, registered.Revision)
	require.NoError(t, reuseErr)
	require.Equal(t, next, b.loadName(t, ctx, b.resolve(t, ctx, registered.ID), next).Current.String())
}

func TestBoardHandler_RenameRejectsNameInUse(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	b := newBoardTest(t, ctx, 1, 32)
	used := uniqueCardName()
	_, err := b.handler.Register(ctx, used)
	require.NoError(t, err)
	other, err := b.handler.Register(ctx, uniqueCardName())
	require.NoError(t, err)

	_, renameErr := b.handler.Rename(ctx, other.ID, other.Revision, used)

	require.ErrorIs(t, renameErr, command.ErrBoardNameAlreadyInUse)
}

// どの操作も、自分が読む境界が画面の revision より後に変わっていれば断り、無いボードは見つからないにする
func TestBoardHandler_RejectsStaleRevisionAndUnknownBoard(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	b := newBoardTest(t, ctx, 1, 32)
	operations := map[string]struct {
		// 境界ごとに、その操作が読む境界を先に進める操作
		touch func(t *testing.T, registered command.ChangedBoard)
		call  func(id uuid.UUID, revision int64) error
	}{
		"rename": {
			touch: func(t *testing.T, registered command.ChangedBoard) {
				_, err := b.handler.Rename(ctx, registered.ID, registered.Revision, uniqueCardName())
				require.NoError(t, err)
			},
			call: func(id uuid.UUID, revision int64) error {
				_, err := b.handler.Rename(ctx, id, revision, uniqueCardName())
				return err
			},
		},
		"change_layout": {
			touch: func(t *testing.T, registered command.ChangedBoard) {
				_, err := b.handler.ChangeLayout(ctx, registered.ID, registered.Revision, publishableLayoutInput())
				require.NoError(t, err)
			},
			call: func(id uuid.UUID, revision int64) error {
				_, err := b.handler.ChangeLayout(ctx, id, revision, layoutInput(2, 2, nil, nil))
				return err
			},
		},
		"change_default_rules": {
			touch: func(t *testing.T, registered command.ChangedBoard) {
				_, err := b.handler.ChangeDefaultRules(ctx, registered.ID, registered.Revision, command.NewBoardDefaultRulesInput(5000, 0, 200, 50, 12, 2, 8, 100, 40))
				require.NoError(t, err)
			},
			call: func(id uuid.UUID, revision int64) error {
				_, err := b.handler.ChangeDefaultRules(ctx, id, revision, command.NewBoardDefaultRulesInput(6000, 0, 200, 50, 12, 2, 8, 100, 40))
				return err
			},
		},
		"publish": {
			touch: func(t *testing.T, registered command.ChangedBoard) {
				// 公開の条件の誤りが先に返らないよう、条件を満たすレイアウトにする
				_, err := b.handler.ChangeLayout(ctx, registered.ID, registered.Revision, publishableLayoutInput())
				require.NoError(t, err)
			},
			call: func(id uuid.UUID, revision int64) error {
				_, err := b.handler.Publish(ctx, id, revision)
				return err
			},
		},
		"delete": {
			touch: func(t *testing.T, registered command.ChangedBoard) {
				_, err := b.handler.Rename(ctx, registered.ID, registered.Revision, uniqueCardName())
				require.NoError(t, err)
			},
			call: func(id uuid.UUID, revision int64) error { return b.handler.Delete(ctx, id, revision) },
		},
	}
	for name, op := range operations {
		t.Run(name+"_stale_revision", func(t *testing.T) {
			registered, err := b.handler.Register(ctx, uniqueCardName())
			require.NoError(t, err)
			op.touch(t, registered)

			require.ErrorIs(t, op.call(registered.ID, registered.Revision), command.ErrRevisionConflict)
		})
		t.Run(name+"_unknown_board", func(t *testing.T) {
			require.ErrorIs(t, op.call(uuid.New(), 1), command.ErrBoardNotFound)
		})
	}
}

// 名前・レイアウト・既定のルール・使用可否は別の境界なので、互いの書き込みで画面の revision を古くしない。
// 公開は今の姿をまるごと出すので、どれかが変わった後の古い revision では断る
func TestBoardHandler_SeparateBoundariesDoNotConflict(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	b := newBoardTest(t, ctx, 1, 32)
	registered, err := b.handler.Register(ctx, uniqueCardName())
	require.NoError(t, err)

	_, renameErr := b.handler.Rename(ctx, registered.ID, registered.Revision, uniqueCardName())
	_, layoutErr := b.handler.ChangeLayout(ctx, registered.ID, registered.Revision, publishableLayoutInput())
	_, rulesErr := b.handler.ChangeDefaultRules(ctx, registered.ID, registered.Revision, command.NewBoardDefaultRulesInput(5000, 0, 200, 50, 12, 2, 8, 100, 40))
	_, availabilityErr := b.handler.ChangeAvailability(ctx, registered.ID, registered.Revision, "available")
	_, publishErr := b.handler.Publish(ctx, registered.ID, registered.Revision)

	require.NoError(t, renameErr)
	require.NoError(t, layoutErr)
	require.NoError(t, rulesErr)
	require.NoError(t, availabilityErr)
	require.ErrorIs(t, publishErr, command.ErrRevisionConflict)
}

func TestBoardHandler_ChangeLayoutReplacesTheWholeLayout(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	b := newBoardTest(t, ctx, 1, 32)
	registered, err := b.handler.Register(ctx, uniqueCardName())
	require.NoError(t, err)
	changed, err := b.handler.ChangeLayout(ctx, registered.ID, registered.Revision, publishableLayoutInput())
	require.NoError(t, err)

	replaced, err := b.handler.ChangeLayout(ctx, registered.ID, changed.Revision, layoutInput(2, 1, tiles(tileInput(1, 0, "base")), nil))

	require.NoError(t, err)
	require.Greater(t, replaced.Revision, changed.Revision)
	layout := b.loadLayout(t, ctx, registered.ID).Layout
	require.Equal(t, boardtest.Size(t, 2, 1), layout.Size())
	require.Len(t, layout.Tiles(), 1)
	require.Empty(t, layout.Connections())
}

func TestBoardHandler_ChangeLayoutKeepsTheRevisionForTheSameLayout(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	b := newBoardTest(t, ctx, 1, 32)
	registered, err := b.handler.Register(ctx, uniqueCardName())
	require.NoError(t, err)
	changed, err := b.handler.ChangeLayout(ctx, registered.ID, registered.Revision, publishableLayoutInput())
	require.NoError(t, err)

	again, err := b.handler.ChangeLayout(ctx, registered.ID, changed.Revision, publishableLayoutInput())

	require.NoError(t, err)
	require.Equal(t, changed, again)
}

// 範囲は固定の値ではなく「デフォルト」の studio_rules から読む。範囲を変えた後は、保存し直すときも新しい範囲で確かめる
func TestBoardHandler_ChangeLayoutUsesTheStudioRuleRange(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	registered, err := newBoardTest(t, ctx, 1, 32).handler.Register(ctx, uniqueCardName())
	require.NoError(t, err)
	narrowed := newBoardTest(t, ctx, 2, 4)

	_, bothErr := narrowed.handler.ChangeLayout(ctx, registered.ID, registered.Revision, layoutInput(8, 8, nil, nil))
	_, widthErr := narrowed.handler.ChangeLayout(ctx, registered.ID, registered.Revision, layoutInput(1, 4, nil, nil))
	_, okErr := narrowed.handler.ChangeLayout(ctx, registered.ID, registered.Revision, layoutInput(4, 2, nil, nil))

	require.Equal(t, input.Errors{
		&input.OutOfRange{Field: "width", Min: 2, Max: 4},
		&input.OutOfRange{Field: "height", Min: 2, Max: 4},
	}, bothErr)
	require.Equal(t, input.Errors{&input.OutOfRange{Field: "width", Min: 2, Max: 4}}, widthErr)
	require.NoError(t, okErr)
}

// ValidateLayout の違反を、入力の項目のパスに写す。つながり・対の a・b は、入力で書いた側のパスにする
func TestBoardHandler_ChangeLayoutMapsViolationsToInputPaths(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	b := newBoardTest(t, ctx, 1, 32)
	registered, err := b.handler.Register(ctx, uniqueCardName())
	require.NoError(t, err)
	tests := map[string]struct {
		layout command.BoardLayoutInput
		want   []input.Error
	}{
		"width_out_of_range_skips_tiles": {
			layout: layoutInput(33, 1, tiles(tileInput(99, 99, "land")), nil),
			want:   []input.Error{&input.OutOfRange{Field: "width", Min: 1, Max: 32}},
		},
		"width_and_height_out_of_range": {
			layout: layoutInput(0, -1, nil, nil),
			want: []input.Error{
				&input.OutOfRange{Field: "width", Min: 1, Max: 32},
				&input.OutOfRange{Field: "height", Min: 1, Max: 32},
			},
		},
		"tile_out_of_range": {
			layout: layoutInput(3, 2, tiles(tileInput(0, 0, "land"), tileInput(3, 2, "land")), nil),
			want: []input.Error{
				&input.OutOfRange{Field: "tiles.1.land.x", Min: 0, Max: 2},
				&input.OutOfRange{Field: "tiles.1.land.y", Min: 0, Max: 1},
			},
		},
		"base_out_of_range": {
			layout: layoutInput(3, 2, tiles(tileInput(3, 0, "base")), nil),
			want:   []input.Error{&input.OutOfRange{Field: "tiles.0.base.x", Min: 0, Max: 2}},
		},
		"checkpoint_out_of_range": {
			layout: layoutInput(3, 2, tiles(tileInput(0, 2, "checkpoint")), nil),
			want:   []input.Error{&input.OutOfRange{Field: "tiles.0.checkpoint.y", Min: 0, Max: 1}},
		},
		"negative_tile_coordinate": {
			layout: layoutInput(3, 2, tiles(tileInput(-1, 0, "land"), tileInput(0, -1, "base")), nil),
			want: []input.Error{
				&input.TooSmall{Field: "tiles.0.land.x", Min: 0},
				&input.TooSmall{Field: "tiles.1.base.y", Min: 0},
			},
		},
		"negative_connection_and_pair_ends": {
			layout: withPairs(layoutInput(3, 3, tiles(tileInput(0, 0, "land")), connections(connectionInput(-1, 0, 0, 0))), pairInput(0, 0, 0, -1)),
			want: []input.Error{
				&input.TooSmall{Field: "connections.0.a.x", Min: 0},
				&input.TooSmall{Field: "pairs.0.b.y", Min: 0},
			},
		},
		"duplicated_tile": {
			layout: layoutInput(3, 3, tiles(tileInput(1, 1, "land"), tileInput(1, 1, "base")), nil),
			want:   []input.Error{&input.Duplicated{Field: "tiles.1"}},
		},
		"connection_end_a_without_tile": {
			layout: layoutInput(3, 3, tiles(tileInput(1, 0, "land")), connections(connectionInput(0, 0, 1, 0))),
			want:   []input.Error{&input.NotFound{Field: "connections.0.a"}},
		},
		"connection_end_b_without_tile_when_ends_are_swapped_in_input": {
			layout: layoutInput(3, 3, tiles(tileInput(1, 0, "land")), connections(connectionInput(1, 0, 0, 0))),
			want:   []input.Error{&input.NotFound{Field: "connections.0.b"}},
		},
		"not_adjacent": {
			layout: layoutInput(3, 3, tiles(tileInput(0, 0, "land"), tileInput(1, 1, "land")), connections(connectionInput(0, 0, 1, 1))),
			want:   []input.Error{&input.NotAdjacent{Field: "connections.0"}},
		},
		"prophecy_shop_out_of_range_uses_input_field_name": {
			layout: layoutInput(3, 2, tiles(tileInput(3, 0, "prophecy_shop")), nil),
			want:   []input.Error{&input.OutOfRange{Field: "tiles.0.prophecyShop.x", Min: 0, Max: 2}},
		},
		"card_shop_out_of_range_uses_input_field_name": {
			layout: layoutInput(3, 2, tiles(tileInput(0, 2, "card_shop")), nil),
			want:   []input.Error{&input.OutOfRange{Field: "tiles.0.cardShop.y", Min: 0, Max: 1}},
		},
		"pair_end_a_without_tile": {
			layout: withPairs(layoutInput(3, 3, tiles(tileInput(1, 0, "warp")), nil), pairInput(0, 0, 1, 0)),
			want:   []input.Error{&input.NotFound{Field: "pairs.0.a"}},
		},
		"pair_end_b_without_tile_when_ends_are_swapped_in_input": {
			layout: withPairs(layoutInput(3, 3, tiles(tileInput(1, 0, "bridge")), nil), pairInput(1, 0, 0, 0)),
			want:   []input.Error{&input.NotFound{Field: "pairs.0.b"}},
		},
		"pair_end_is_not_pairable_when_ends_are_swapped_in_input": {
			layout: withPairs(layoutInput(3, 3, tiles(tileInput(0, 0, "warp"), tileInput(1, 0, "land")), nil), pairInput(1, 0, 0, 0)),
			want:   []input.Error{&input.NotPairable{Field: "pairs.0.a"}},
		},
		"pair_of_different_kinds": {
			layout: withPairs(layoutInput(3, 3, tiles(tileInput(0, 0, "warp"), tileInput(2, 2, "bridge")), nil), pairInput(0, 0, 2, 2)),
			want:   []input.Error{&input.PairKindMismatch{Field: "pairs.0"}},
		},
		"pair_with_itself": {
			layout: withPairs(layoutInput(3, 3, tiles(tileInput(0, 0, "warp")), nil), pairInput(0, 0, 0, 0)),
			want:   []input.Error{&input.PairedWithSelf{Field: "pairs.0"}},
		},
		"tile_in_two_pairs": {
			layout: withPairs(layoutInput(3, 3, tiles(tileInput(0, 0, "warp"), tileInput(1, 0, "warp"), tileInput(2, 0, "warp")), nil), pairInput(0, 0, 1, 0), pairInput(2, 0, 0, 0)),
			want:   []input.Error{&input.Duplicated{Field: "pairs.1.b"}},
		},
		"duplicated_pair": {
			layout: withPairs(layoutInput(3, 3, tiles(tileInput(0, 0, "warp"), tileInput(2, 2, "warp")), nil), pairInput(0, 0, 2, 2), pairInput(2, 2, 0, 0)),
			want:   []input.Error{&input.Duplicated{Field: "pairs.1"}},
		},
		"duplicated_connection": {
			layout: layoutInput(3, 3, tiles(tileInput(0, 0, "land"), tileInput(1, 0, "land")), connections(connectionInput(0, 0, 1, 0), connectionInput(1, 0, 0, 0))),
			want:   []input.Error{&input.Duplicated{Field: "connections.1"}},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := b.handler.ChangeLayout(ctx, registered.ID, registered.Revision, tt.layout)

			invalid, ok := input.AsErrors(err)
			require.True(t, ok)
			require.Equal(t, tt.want, []input.Error(invalid))
			require.Empty(t, b.loadLayout(t, ctx, registered.ID).Layout.Tiles())
		})
	}
}

func TestBoardHandler_ChangeLayoutReturnsAnInternalErrorForShapesTheInputRulesOut(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	b := newBoardTest(t, ctx, 1, 32)
	registered, err := b.handler.Register(ctx, uniqueCardName())
	require.NoError(t, err)
	tests := map[string]command.BoardTileInput{
		"unknown_kind":            tileInput(1, 1, "water"),
		"unknown_element":         tileInputWithElement(1, 1, "land", "light"),
		"land_without_element":    tileInputWithElement(1, 1, "land", ""),
		"base_with_element":       tileInputWithElement(1, 1, "base", "fire"),
		"checkpoint_with_element": tileInputWithElement(1, 1, "checkpoint", "multi"),
	}
	for name, tile := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := b.handler.ChangeLayout(ctx, registered.ID, registered.Revision, layoutInput(3, 3, tiles(tile), nil))

			require.Error(t, err)
			_, isInput := input.AsErrors(err)
			require.False(t, isInput)
		})
	}
}

// 離れた転送円・橋の対と、施設・相手のいない転送円も保存でき、読み直すと同じ形で戻る
func TestBoardHandler_ChangeLayoutSavesSpecialTilesAndPairs(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	b := newBoardTest(t, ctx, 1, 32)
	registered, err := b.handler.Register(ctx, uniqueCardName())
	require.NoError(t, err)
	layout := withPairs(layoutInput(4, 2,
		tiles(
			tileInput(0, 0, "warp"), tileInput(3, 1, "warp"), tileInput(1, 0, "bridge"), tileInput(2, 1, "bridge"), tileInput(2, 0, "warp"),
			tileInput(0, 1, "sanctuary"), tileInput(1, 1, "shrine"), tileInput(3, 0, "prophecy_shop"),
		), nil), pairInput(3, 1, 0, 0), pairInput(1, 0, 2, 1))

	_, changeErr := b.handler.ChangeLayout(ctx, registered.ID, registered.Revision, layout)

	require.NoError(t, changeErr)
	saved := b.loadLayout(t, ctx, registered.ID).Layout
	require.Len(t, saved.Tiles(), 8)
	require.Equal(t, []board.Pair{boardtest.Pair(t, 0, 0, 3, 1), boardtest.Pair(t, 1, 0, 2, 1)}, saved.Pairs())
}

// レイアウト・既定のルールは状態によらず変えられる（core#226 の決定 D）
func TestBoardHandler_ChangesThePublishedBoard(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	b := newBoardTest(t, ctx, 1, 32)
	published := b.published(t, ctx)

	_, renameErr := b.handler.Rename(ctx, published.ID, published.Revision, uniqueCardName())
	_, layoutErr := b.handler.ChangeLayout(ctx, published.ID, published.Revision, layoutInput(3, 3, nil, nil))
	_, rulesErr := b.handler.ChangeDefaultRules(ctx, published.ID, published.Revision, command.NewBoardDefaultRulesInput(5000, 0, 200, 50, 12, 2, 8, 100, 40))

	require.NoError(t, renameErr)
	require.NoError(t, layoutErr)
	require.NoError(t, rulesErr)
	require.Equal(t, master.PublishReference{Available: true, Published: true}, b.loadReference(t, ctx, published.ID))
}

func TestBoardHandler_ChangeDefaultRulesSavesAllValues(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	b := newBoardTest(t, ctx, 1, 32)
	registered, err := b.handler.Register(ctx, uniqueCardName())
	require.NoError(t, err)

	changed, err := b.handler.ChangeDefaultRules(ctx, registered.ID, registered.Revision, command.NewBoardDefaultRulesInput(5000, 0, 200, 50, 12, 2, 8, 100, 40))

	require.NoError(t, err)
	require.Greater(t, changed.Revision, registered.Revision)
	require.Equal(t, boardtest.DefaultRules(t, 5000, 0, 200, 50, 12, 2, 8, 100, 40), b.loadDefaultRules(t, ctx, registered.ID).DefaultRules)
}

func TestBoardHandler_ChangeDefaultRulesKeepsTheRevisionForTheSameValues(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	b := newBoardTest(t, ctx, 1, 32)
	registered, err := b.handler.Register(ctx, uniqueCardName())
	require.NoError(t, err)

	same, err := b.handler.ChangeDefaultRules(ctx, registered.ID, registered.Revision, command.NewBoardDefaultRulesInput(8000, 600, 300, 100, 30, 1, 6, 100, 20))

	require.NoError(t, err)
	require.Equal(t, registered, same)
}

func TestBoardHandler_ChangeDefaultRulesMapsViolationsToInputPaths(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	b := newBoardTest(t, ctx, 1, 32)
	registered, err := b.handler.Register(ctx, uniqueCardName())
	require.NoError(t, err)
	tests := map[string]struct {
		rules command.BoardDefaultRulesInput
		want  []input.Error
	}{
		"zero_target": {
			rules: command.NewBoardDefaultRulesInput(0, 0, 0, 0, 30, 1, 6, 100, 20),
			want: []input.Error{
				&input.TooSmall{Field: "targetMagic", Min: 1},
				&input.NotGreaterThan{Field: "targetMagic", Than: "startingMagic"},
			},
		},
		"negative_starting": {
			rules: command.NewBoardDefaultRulesInput(100, -1, 0, 0, 30, 1, 6, 100, 20),
			want:  []input.Error{&input.TooSmall{Field: "startingMagic", Min: 0}},
		},
		"negative_bonuses": {
			rules: command.NewBoardDefaultRulesInput(100, 0, -1, -2, 30, 1, 6, 100, -3),
			want: []input.Error{
				&input.TooSmall{Field: "lapBonus", Min: 0},
				&input.TooSmall{Field: "checkpointBonus", Min: 0},
				&input.TooSmall{Field: "lapBonusPerTerritory", Min: 0},
			},
		},
		"target_equal_to_starting": {
			rules: command.NewBoardDefaultRulesInput(600, 600, 0, 0, 30, 1, 6, 100, 20),
			want:  []input.Error{&input.NotGreaterThan{Field: "targetMagic", Than: "startingMagic"}},
		},
		"zero_round_limit_dice_min_and_base_land_value": {
			rules: command.NewBoardDefaultRulesInput(8000, 600, 300, 100, 0, 0, 6, 0, 20),
			want: []input.Error{
				&input.TooSmall{Field: "roundLimit", Min: 1},
				&input.TooSmall{Field: "diceMin", Min: 1},
				&input.TooSmall{Field: "baseLandValue", Min: 1},
			},
		},
		"dice_max_equal_to_dice_min": {
			rules: command.NewBoardDefaultRulesInput(8000, 600, 300, 100, 30, 3, 3, 100, 20),
			want:  []input.Error{&input.NotGreaterThan{Field: "diceMax", Than: "diceMin"}},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := b.handler.ChangeDefaultRules(ctx, registered.ID, registered.Revision, tt.rules)

			invalid, ok := input.AsErrors(err)
			require.True(t, ok)
			require.Equal(t, tt.want, []input.Error(invalid))
		})
	}
}

// 使用可なら、満たしていない条件をすべて返す。大きさの範囲は、範囲が狭まった後のボードで外れる
func TestBoardHandler_PublishReturnsEveryUnmetCondition(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	b := newBoardTest(t, ctx, 1, 32)
	registered, err := b.handler.Register(ctx, uniqueCardName())
	require.NoError(t, err)
	narrowed := newBoardTest(t, ctx, 1, 4)

	_, publishErr := narrowed.handler.Publish(ctx, registered.ID, registered.Revision)

	var refused *command.NotPublishableError
	require.ErrorAs(t, publishErr, &refused)
	require.ElementsMatch(t, []command.PublishProblem{
		command.BoardPublishProblem{Kind: command.BoardPublishProblemBaseCount, Positions: []command.BoardPosition{}},
		command.BoardPublishProblem{Kind: command.BoardPublishProblemNoCheckpoint, Positions: []command.BoardPosition{}},
		command.BoardPublishProblem{Kind: command.BoardPublishProblemSizeOutOfRange, Positions: []command.BoardPosition{}},
	}, refused.Problems)
	require.Equal(t, master.PublishReference{Available: true}, b.loadReference(t, ctx, registered.ID))
}

// 使用不可なら中身を確かめずに公開できる（使用不可にしたことを game に伝えるため）
func TestBoardHandler_PublishDoesNotCheckTheLayoutWhenUnavailable(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	b := newBoardTest(t, ctx, 1, 32)
	registered, err := b.handler.Register(ctx, uniqueCardName())
	require.NoError(t, err)
	unavailable, err := b.handler.ChangeAvailability(ctx, registered.ID, registered.Revision, "unavailable")
	require.NoError(t, err)

	_, publishErr := b.handler.Publish(ctx, registered.ID, unavailable.Revision)

	require.NoError(t, publishErr)
	require.Equal(t, master.PublishReference{Published: true}, b.loadReference(t, ctx, registered.ID))
}

// 公開は何度でもでき、そのたびに Snapshot を出す。使用可否と公開は互いに変えない
func TestBoardHandler_PublishIssuesASnapshotEveryTimeAndKeepsTheAvailability(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	b := newBoardTest(t, ctx, 1, 32)
	published := b.published(t, ctx)

	again, err := b.handler.Publish(ctx, published.ID, published.Revision)
	require.NoError(t, err)
	unavailable, err := b.handler.ChangeAvailability(ctx, published.ID, again.Revision, "unavailable")
	require.NoError(t, err)
	same, err := b.handler.ChangeAvailability(ctx, published.ID, unavailable.Revision, "unavailable")
	require.NoError(t, err)

	require.Greater(t, again.Revision, published.Revision)
	require.Greater(t, unavailable.Revision, again.Revision)
	require.Equal(t, unavailable, same)
	require.Equal(t, master.PublishReference{Published: true}, b.loadReference(t, ctx, published.ID))
}

func TestBoardHandler_ChangeAvailabilityRejectsUnknownValue(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	b := newBoardTest(t, ctx, 1, 32)

	_, err := b.handler.ChangeAvailability(ctx, uuid.New(), 0, "retired")

	require.Equal(t, input.Errors{&input.InvalidFormat{Field: "availability"}}, err)
}

// 削除すると以後の操作は、画面が削除の前に見た revision でも削除済みになり、名前はほかのボードが使える
func TestBoardHandler_DeleteStopsLaterOperationsAndReleasesTheName(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	b := newBoardTest(t, ctx, 1, 32)
	name := uniqueCardName()
	registered, err := b.handler.Register(ctx, name)
	require.NoError(t, err)
	changed, err := b.handler.ChangeLayout(ctx, registered.ID, registered.Revision, publishableLayoutInput())
	require.NoError(t, err)

	require.NoError(t, b.handler.Delete(ctx, registered.ID, changed.Revision))
	_, renameErr := b.handler.Rename(ctx, registered.ID, changed.Revision, uniqueCardName())
	_, layoutErr := b.handler.ChangeLayout(ctx, registered.ID, changed.Revision, publishableLayoutInput())
	_, rulesErr := b.handler.ChangeDefaultRules(ctx, registered.ID, changed.Revision, command.NewBoardDefaultRulesInput(5000, 0, 200, 50, 12, 2, 8, 100, 40))
	_, publishErr := b.handler.Publish(ctx, registered.ID, changed.Revision)
	deleteErr := b.handler.Delete(ctx, registered.ID, changed.Revision)
	_, reuseErr := b.handler.Register(ctx, name)

	require.ErrorIs(t, renameErr, command.ErrBoardDeleted)
	require.ErrorIs(t, layoutErr, command.ErrBoardDeleted)
	require.ErrorIs(t, rulesErr, command.ErrBoardDeleted)
	require.ErrorIs(t, publishErr, command.ErrBoardDeleted)
	require.ErrorIs(t, deleteErr, command.ErrBoardDeleted)
	require.NoError(t, reuseErr)
}

// 削除は 4 つの境界のどれが進んでいても古い revision で消さず、公開したことがあれば消さない
func TestBoardHandler_DeleteRejectsStaleRevisionAndPublished(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	b := newBoardTest(t, ctx, 1, 32)
	registered, err := b.handler.Register(ctx, uniqueCardName())
	require.NoError(t, err)
	_, err = b.handler.ChangeDefaultRules(ctx, registered.ID, registered.Revision, command.NewBoardDefaultRulesInput(5000, 0, 200, 50, 12, 2, 8, 100, 40))
	require.NoError(t, err)
	published := b.published(t, ctx)

	staleErr := b.handler.Delete(ctx, registered.ID, registered.Revision)
	publishedErr := b.handler.Delete(ctx, published.ID, published.Revision)

	require.ErrorIs(t, staleErr, command.ErrRevisionConflict)
	require.ErrorIs(t, publishedErr, command.ErrBoardAlreadyPublished)
}

func TestBoardHandler_CheckLayoutReportsProblemsAndSavesNothing(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	b := newBoardTest(t, ctx, 1, 32)
	registered, err := b.handler.Register(ctx, uniqueCardName())
	require.NoError(t, err)
	unreachable := layoutInput(3, 3,
		tiles(tileInput(0, 0, "base"), tileInput(1, 0, "checkpoint"), tileInput(2, 2, "land")),
		connections(connectionInput(0, 0, 1, 0)))
	unpaired := layoutInput(3, 3,
		tiles(tileInput(0, 0, "base"), tileInput(1, 0, "checkpoint"), tileInput(2, 0, "warp"), tileInput(0, 1, "bridge")),
		connections(connectionInput(0, 0, 1, 0), connectionInput(1, 0, 2, 0), connectionInput(0, 0, 0, 1)))

	empty, err := b.handler.CheckLayout(ctx, layoutInput(3, 3, nil, nil))
	require.NoError(t, err)
	unreachableProblems, err := b.handler.CheckLayout(ctx, unreachable)
	require.NoError(t, err)
	unpairedProblems, err := b.handler.CheckLayout(ctx, unpaired)
	require.NoError(t, err)
	publishable, err := b.handler.CheckLayout(ctx, publishableLayoutInput())
	require.NoError(t, err)

	require.Equal(t, []command.BoardPublishProblem{
		{Kind: command.BoardPublishProblemBaseCount, Positions: []command.BoardPosition{}},
		{Kind: command.BoardPublishProblemNoCheckpoint, Positions: []command.BoardPosition{}},
	}, empty)
	require.Equal(t, []command.BoardPublishProblem{
		{Kind: command.BoardPublishProblemUnreachableTiles, Positions: []command.BoardPosition{command.NewBoardPosition(2, 2)}},
	}, unreachableProblems)
	require.Equal(t, []command.BoardPublishProblem{
		{Kind: command.BoardPublishProblemUnpairedTiles, Positions: []command.BoardPosition{command.NewBoardPosition(2, 0), command.NewBoardPosition(0, 1)}},
	}, unpairedProblems)
	require.Empty(t, publishable)
	// 保存していないので、ボードは登録の直後のまま
	require.Empty(t, b.loadLayout(t, ctx, registered.ID).Layout.Tiles())
}

// 入力の誤りは保存（ChangeLayout）と同じ写し方を通る。範囲も保存と同じく studio_rules から読む
func TestBoardHandler_CheckLayoutReturnsTheSameInputErrorsAsChangeLayout(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	b := newBoardTest(t, ctx, 2, 4)
	registered, err := b.handler.Register(ctx, uniqueCardName())
	require.NoError(t, err)
	layouts := []command.BoardLayoutInput{
		layoutInput(8, 1, tiles(tileInput(99, 99, "land")), nil),
		layoutInput(3, 3, tiles(tileInput(5, 0, "base"), tileInput(0, 0, "land"), tileInput(0, 0, "base")), connections(connectionInput(0, 0, 1, 1), connectionInput(2, 2, 1, 2))),
	}

	for _, layout := range layouts {
		_, saveErr := b.handler.ChangeLayout(ctx, registered.ID, registered.Revision, layout)
		_, checkErr := b.handler.CheckLayout(ctx, layout)

		invalid, ok := input.AsErrors(checkErr)
		require.True(t, ok)
		require.NotEmpty(t, invalid)
		require.Equal(t, saveErr, checkErr)
	}
}

// ボードのコマンドのテストの道具。範囲は「デフォルト」の studio_rules を読む代わりに、作るときに決める
type boardTest struct {
	store      domain.EventStore
	identifier domain.Identifier[board.ID]
	handler    *command.BoardHandler
}

func newBoardTest(t *testing.T, ctx context.Context, minSize, maxSize int) boardTest {
	t.Helper()
	registry := loadRegistry(t, ctx)
	store, err := eventstore.New(registry, board.Types())
	require.NoError(t, err)
	spec := studiorule.BoardSpec{Size: boardtest.SizeRange(t, minSize, maxSize)}
	getRules := func(context.Context) (studiorule.BoardSpec, error) { return spec, nil }
	boardIdentifier := identifier.New(registry, board.NewID)
	return boardTest{store: store, identifier: boardIdentifier, handler: command.NewBoardHandler(store, boardIdentifier, getRules, time.Now)}
}

func (b boardTest) resolve(t *testing.T, ctx context.Context, publicID uuid.UUID) board.ID {
	t.Helper()
	boardID, err := b.identifier.Resolve(ctx, publicID)
	require.NoError(t, err)
	return boardID
}

// コマンドと同じく、レイアウトのタグで読む
func (b boardTest) loadLayout(t *testing.T, ctx context.Context, publicID uuid.UUID) board.ChangeLayoutState {
	t.Helper()
	state, _ := loadBoardState(t, ctx, b, board.ChangeLayoutCommand{BoardID: b.resolve(t, ctx, publicID)})
	return state
}

// コマンドと同じく、既定のルールのタグで読む
func (b boardTest) loadDefaultRules(t *testing.T, ctx context.Context, publicID uuid.UUID) board.ChangeDefaultRulesState {
	t.Helper()
	state, _ := loadBoardState(t, ctx, b, board.ChangeDefaultRulesCommand{BoardID: b.resolve(t, ctx, publicID)})
	return state
}

func (b boardTest) loadReference(t *testing.T, ctx context.Context, publicID uuid.UUID) master.PublishReference {
	t.Helper()
	boardID := b.resolve(t, ctx, publicID)
	return loadPublishReference(t, ctx, b.store, boardID, board.PublishReferenceTags, board.EvolvePublishReference)
}

// 公開の条件を満たすレイアウトで公開したボード
func (b boardTest) published(t *testing.T, ctx context.Context) command.ChangedBoard {
	t.Helper()
	registered, err := b.handler.Register(ctx, uniqueCardName())
	require.NoError(t, err)
	changed, err := b.handler.ChangeLayout(ctx, registered.ID, registered.Revision, publishableLayoutInput())
	require.NoError(t, err)
	published, err := b.handler.Publish(ctx, registered.ID, changed.Revision)
	require.NoError(t, err)
	return published
}

func loadBoardState[S any](t *testing.T, ctx context.Context, b boardTest, command domain.Command[S]) (S, int64) {
	t.Helper()
	loaded, err := b.store.Load(ctx, append(command.RevisionTags(), command.ReferenceTags()...)...)
	require.NoError(t, err)
	state, err := command.Evolve(loaded)
	require.NoError(t, err)
	return state, domain.LastPositionOf(command.RevisionTags(), loaded)
}

type boardNameInfo struct {
	Current  board.Name
	Position int64
}

// コマンドと同じく、ボードの名前のタグと 1 つの名前のタグで名簿を読む。Position はこのボードの revision のタグの最後の位置
func (b boardTest) loadName(t *testing.T, ctx context.Context, boardID board.ID, nameValue string) boardNameInfo {
	t.Helper()
	name, err := board.NewName(nameValue)
	require.NoError(t, err)
	state, position := loadBoardState(t, ctx, b, board.RenameCommand{BoardID: boardID, Name: name})
	return boardNameInfo{Current: state.Current, Position: position}
}

// 土地には火属性を付ける（属性を確かめないテストで、属性の誤りが出ないように）
func tileInput(x, y int, kind string) command.BoardTileInput {
	if kind == "land" {
		return tileInputWithElement(x, y, kind, "fire")
	}
	return command.BoardTileInput{X: x, Y: y, Kind: kind}
}

func tileInputWithElement(x, y int, kind, element string) command.BoardTileInput {
	return command.BoardTileInput{X: x, Y: y, Kind: kind, Element: element}
}

func connectionInput(ax, ay, bx, by int) command.BoardConnectionInput {
	return command.BoardConnectionInput{A: command.NewBoardPosition(ax, ay), B: command.NewBoardPosition(bx, by)}
}

func pairInput(ax, ay, bx, by int) command.BoardPairInput {
	return command.BoardPairInput{A: command.NewBoardPosition(ax, ay), B: command.NewBoardPosition(bx, by)}
}

func layoutInput(width, height int, tiles []command.BoardTileInput, connections []command.BoardConnectionInput) command.BoardLayoutInput {
	return command.BoardLayoutInput{Width: width, Height: height, Tiles: tiles, Connections: connections}
}

func withPairs(layout command.BoardLayoutInput, pairs ...command.BoardPairInput) command.BoardLayoutInput {
	layout.Pairs = pairs
	return layout
}

func tiles(inputs ...command.BoardTileInput) []command.BoardTileInput {
	return inputs
}

func connections(inputs ...command.BoardConnectionInput) []command.BoardConnectionInput {
	return inputs
}

// 拠点 → 土地 → チェックポイントが横に並ぶ、公開の条件を満たす 3×3
func publishableLayoutInput() command.BoardLayoutInput {
	return layoutInput(3, 3,
		tiles(tileInput(0, 0, "base"), tileInput(1, 0, "land"), tileInput(2, 0, "checkpoint")),
		connections(connectionInput(0, 0, 1, 0), connectionInput(1, 0, 2, 0)))
}
