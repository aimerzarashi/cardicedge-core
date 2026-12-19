package board_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board/boardtest"
)

func TestNewWidthAndHeight_RejectASizeOutsideTheRange(t *testing.T) {
	tests := map[string]struct {
		value            int
		minSize, maxSize int
	}{
		"above_max":         {value: 33, minSize: 1, maxSize: 32},
		"zero":              {value: 0, minSize: 1, maxSize: 32},
		"below_min":         {value: 3, minSize: 4, maxSize: 32},
		"above_lowered_max": {value: 8, minSize: 1, maxSize: 7},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			rules := boardtest.SizeRange(t, tt.minSize, tt.maxSize)

			_, widthErr := board.NewWidth(tt.value, rules)
			_, heightErr := board.NewHeight(tt.value, rules)

			require.ErrorIs(t, widthErr, board.ErrSizeOutOfRange)
			require.ErrorIs(t, heightErr, board.ErrSizeOutOfRange)
		})
	}
}

func TestNewWidthAndHeight_AcceptASizeAtTheRangeEnds(t *testing.T) {
	rules := boardtest.SizeRange(t, 4, 10)
	for _, value := range []int{4, 10} {
		width, widthErr := board.NewWidth(value, rules)
		height, heightErr := board.NewHeight(value, rules)

		require.NoError(t, errors.Join(widthErr, heightErr))
		require.Equal(t, value, width.Int())
		require.Equal(t, value, height.Int())
	}
}

func TestNewSizeRange_RejectsAnInvalidRange(t *testing.T) {
	tests := map[string]struct {
		minSize, maxSize int
	}{
		"zero_min_size":           {minSize: 0, maxSize: 32},
		"negative_min_size":       {minSize: -1, maxSize: 32},
		"zero_max_size":           {minSize: 1, maxSize: 0},
		"max_size_below_min_size": {minSize: 5, maxSize: 4},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			minSize, minErr := board.NewMinSize(tt.minSize)
			maxSize, maxErr := board.NewMaxSize(tt.maxSize)
			if minErr != nil || maxErr != nil {
				require.ErrorIs(t, errors.Join(minErr, maxErr), board.ErrSizeRangeInvalid)
				return
			}

			_, err := board.NewSizeRange(minSize, maxSize)

			require.ErrorIs(t, err, board.ErrSizeRangeInvalid)
		})
	}
}

func TestNewSizeRange_AcceptsASingleSizeRange(t *testing.T) {
	_ = boardtest.SizeRange(t, 8, 8)
}

func TestSizeRange_ContainsAndClamp(t *testing.T) {
	rules := boardtest.SizeRange(t, 4, 10)
	tests := map[string]struct {
		size      int
		contained bool
		clamped   int
	}{
		"below_min": {size: 3, contained: false, clamped: 4},
		"min":       {size: 4, contained: true, clamped: 4},
		"inside":    {size: 8, contained: true, clamped: 8},
		"max":       {size: 10, contained: true, clamped: 10},
		"above_max": {size: 11, contained: false, clamped: 10},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			require.Equal(t, tt.contained, rules.Contains(tt.size))
			require.Equal(t, tt.clamped, rules.Clamp(tt.size))
		})
	}
}

// レイアウトの理由の後に、大きさの範囲の理由を並べる。範囲は幅・高さのどちらが外れても理由になる
func TestLayout_PublishProblemsAddsTheSizeRangeLast(t *testing.T) {
	tests := map[string]struct {
		layout           board.Layout
		minSize, maxSize int
		want             []board.PublishProblem
	}{
		"inside_range":     {layout: richLayout(t), minSize: 1, maxSize: 32},
		"width_above_max":  {layout: richLayout(t), minSize: 1, maxSize: 3, want: []board.PublishProblem{{Kind: board.PublishProblemSizeOutOfRange}}},
		"height_below_min": {layout: richLayout(t), minSize: 3, maxSize: 32, want: []board.PublishProblem{{Kind: board.PublishProblemSizeOutOfRange}}},
		"after_layout_problems": {
			layout: board.EmptyLayout(boardtest.Size(t, 4, 4)), minSize: 5, maxSize: 32,
			want: []board.PublishProblem{
				{Kind: board.PublishProblemBaseCount},
				{Kind: board.PublishProblemNoCheckpoint},
				{Kind: board.PublishProblemSizeOutOfRange},
			},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			problems := tt.layout.PublishProblems(boardtest.SizeRange(t, tt.minSize, tt.maxSize))

			require.Equal(t, tt.want, problems)
		})
	}
}

func TestNewTileKind_AcceptsEveryKind(t *testing.T) {
	for _, value := range []string{"land", "base", "checkpoint", "warp", "bridge", "sanctuary", "shrine", "prophecy_shop", "card_shop"} {
		t.Run(value, func(t *testing.T) {
			kind, err := board.NewTileKind(value)

			require.NoError(t, err)
			require.Equal(t, value, kind.String())
		})
	}
}

func TestNewTileKind_RejectsAnUnknownValue(t *testing.T) {
	_, err := board.NewTileKind("water")

	require.ErrorIs(t, err, board.ErrTileKindUnknown)
}

func TestNewName_TrimsAndChecksLength(t *testing.T) {
	name, err := board.NewName("  草原  ")
	require.NoError(t, err)
	require.Equal(t, "草原", name.String())

	_, err = board.NewName(strings.Repeat("あ", board.MaxNameLength))
	require.NoError(t, err)
}

func TestNewName_RejectsAnInvalidValue(t *testing.T) {
	tests := map[string]struct {
		value string
		want  error
	}{
		"blank":    {value: " 　", want: board.ErrNameEmpty},
		"too_long": {value: strings.Repeat("あ", board.MaxNameLength+1), want: board.ErrNameTooLong},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := board.NewName(tt.value)

			require.ErrorIs(t, err, tt.want)
		})
	}
}

func TestNewDefaultRules_ChecksEachRule(t *testing.T) {
	tests := map[string]struct {
		target, starting, lap, checkpoint, roundLimit, diceMin, diceMax, baseLandValue, lapBonusPerTerritory int
		wantErrs                                                                                             []error
	}{
		"minimum":                          {target: 1, starting: 0, lap: 0, checkpoint: 0, roundLimit: 1, diceMin: 1, diceMax: 2, baseLandValue: 1},
		"beyond_default_values":            {target: 1_000_000, starting: 999_999, lap: 1_000_000, checkpoint: 1_000_000, roundLimit: 1_000_000, diceMin: 1_000, diceMax: 1_000_000, baseLandValue: 100, lapBonusPerTerritory: 1_000_000},
		"zero_target":                      {target: 0, starting: 0, lap: 0, checkpoint: 0, roundLimit: 1, diceMin: 1, diceMax: 6, baseLandValue: 100, wantErrs: []error{board.ErrTargetMagicTooSmall, board.ErrTargetMagicNotGreaterThanStartingMagic}},
		"negative_target":                  {target: -1, starting: 0, lap: 0, checkpoint: 0, roundLimit: 1, diceMin: 1, diceMax: 6, baseLandValue: 100, wantErrs: []error{board.ErrTargetMagicTooSmall, board.ErrTargetMagicNotGreaterThanStartingMagic}},
		"negative_starting":                {target: 100, starting: -1, lap: 0, checkpoint: 0, roundLimit: 1, diceMin: 1, diceMax: 6, baseLandValue: 100, wantErrs: []error{board.ErrStartingMagicTooSmall}},
		"negative_lap_bonus":               {target: 100, starting: 0, lap: -1, checkpoint: 0, roundLimit: 1, diceMin: 1, diceMax: 6, baseLandValue: 100, wantErrs: []error{board.ErrLapBonusTooSmall}},
		"negative_checkpoint_bonus":        {target: 100, starting: 0, lap: 0, checkpoint: -1, roundLimit: 1, diceMin: 1, diceMax: 6, baseLandValue: 100, wantErrs: []error{board.ErrCheckpointBonusTooSmall}},
		"target_equal_to_starting":         {target: 600, starting: 600, lap: 0, checkpoint: 0, roundLimit: 1, diceMin: 1, diceMax: 6, baseLandValue: 100, wantErrs: []error{board.ErrTargetMagicNotGreaterThanStartingMagic}},
		"target_less_than_starting":        {target: 500, starting: 600, lap: 0, checkpoint: 0, roundLimit: 1, diceMin: 1, diceMax: 6, baseLandValue: 100, wantErrs: []error{board.ErrTargetMagicNotGreaterThanStartingMagic}},
		"zero_round_limit":                 {target: 100, starting: 0, lap: 0, checkpoint: 0, roundLimit: 0, diceMin: 1, diceMax: 6, baseLandValue: 100, wantErrs: []error{board.ErrRoundLimitTooSmall}},
		"zero_dice_min":                    {target: 100, starting: 0, lap: 0, checkpoint: 0, roundLimit: 1, diceMin: 0, diceMax: 6, baseLandValue: 100, wantErrs: []error{board.ErrDiceMinTooSmall}},
		"dice_max_less_than_dice_min":      {target: 100, starting: 0, lap: 0, checkpoint: 0, roundLimit: 1, diceMin: 4, diceMax: 3, baseLandValue: 100, wantErrs: []error{board.ErrDiceMaxNotGreaterThanDiceMin}},
		"dice_max_equal_to_dice_min":       {target: 100, starting: 0, lap: 0, checkpoint: 0, roundLimit: 1, diceMin: 3, diceMax: 3, baseLandValue: 100, wantErrs: []error{board.ErrDiceMaxNotGreaterThanDiceMin}},
		"zero_base_land_value":             {target: 100, starting: 0, lap: 0, checkpoint: 0, roundLimit: 1, diceMin: 1, diceMax: 6, baseLandValue: 0, wantErrs: []error{board.ErrBaseLandValueTooSmall}},
		"negative_lap_bonus_per_territory": {target: 100, starting: 0, lap: 0, checkpoint: 0, roundLimit: 1, diceMin: 1, diceMax: 6, baseLandValue: 100, lapBonusPerTerritory: -1, wantErrs: []error{board.ErrLapBonusPerTerritoryTooSmall}},
		"reports_all_violations": {target: 0, starting: 0, lap: -1, checkpoint: -1, roundLimit: 0, diceMin: 0, diceMax: -1, baseLandValue: 0, lapBonusPerTerritory: -1, wantErrs: []error{
			board.ErrTargetMagicTooSmall, board.ErrLapBonusTooSmall, board.ErrCheckpointBonusTooSmall, board.ErrTargetMagicNotGreaterThanStartingMagic,
			board.ErrRoundLimitTooSmall, board.ErrDiceMinTooSmall, board.ErrBaseLandValueTooSmall, board.ErrLapBonusPerTerritoryTooSmall,
		}},
	}
	all := []error{
		board.ErrTargetMagicTooSmall, board.ErrStartingMagicTooSmall, board.ErrLapBonusTooSmall, board.ErrCheckpointBonusTooSmall,
		board.ErrTargetMagicNotGreaterThanStartingMagic, board.ErrRoundLimitTooSmall, board.ErrDiceMinTooSmall, board.ErrDiceMaxNotGreaterThanDiceMin, board.ErrBaseLandValueTooSmall,
		board.ErrLapBonusPerTerritoryTooSmall,
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			rules, err := board.NewDefaultRules(tt.target, tt.starting, tt.lap, tt.checkpoint, tt.roundLimit, tt.diceMin, tt.diceMax, tt.baseLandValue, tt.lapBonusPerTerritory)

			if len(tt.wantErrs) == 0 {
				require.NoError(t, err)
				require.Equal(t, []int{tt.target, tt.starting, tt.lap, tt.checkpoint, tt.roundLimit, tt.diceMin, tt.diceMax, tt.baseLandValue, tt.lapBonusPerTerritory},
					[]int{rules.TargetMagic, rules.StartingMagic, rules.LapBonus, rules.CheckpointBonus, rules.RoundLimit, rules.DiceMin, rules.DiceMax, rules.BaseLandValue, rules.LapBonusPerTerritory})
				return
			}
			got := slices.DeleteFunc(slices.Clone(all), func(e error) bool { return !errors.Is(err, e) })
			require.ElementsMatch(t, tt.wantErrs, got)
		})
	}
}

// 登録の直後の値が、保存のときの決まりを満たさなければ、登録しただけで違反のボードができてしまう
func TestInitialDefaultRules_SatisfiesTheRules(t *testing.T) {
	rules := board.InitialDefaultRules()

	checked, err := board.NewDefaultRules(rules.TargetMagic, rules.StartingMagic, rules.LapBonus, rules.CheckpointBonus, rules.RoundLimit, rules.DiceMin, rules.DiceMax, rules.BaseLandValue, rules.LapBonusPerTerritory)

	require.NoError(t, err)
	require.Equal(t, rules, checked)
	require.Equal(t, initialDefaultRules(t), rules)
}

func TestNewXAndY_AcceptZeroOrMore(t *testing.T) {
	tests := map[string]struct {
		value   int
		wantErr bool
	}{
		"zero":     {value: 0},
		"positive": {value: 31},
		"negative": {value: -1, wantErr: true},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			x, xErr := board.NewX(tt.value)
			y, yErr := board.NewY(tt.value)

			if tt.wantErr {
				require.ErrorIs(t, xErr, board.ErrPositionNegative)
				require.ErrorIs(t, yErr, board.ErrPositionNegative)
				return
			}
			require.NoError(t, errors.Join(xErr, yErr))
			require.Equal(t, tt.value, x.Int())
			require.Equal(t, tt.value, y.Int())
		})
	}
}

func TestValidateLayout_ReportsEachViolationWithItsPlace(t *testing.T) {
	size := boardtest.Size(t, 3, 2)
	land := func(x, y int) board.Tile { return boardtest.Tile(t, x, y, "land", "fire") }
	tests := map[string]struct {
		tiles       []board.Tile
		connections []board.Connection
		pairs       []board.Pair
		want        []board.LayoutViolation
	}{
		"valid": {tiles: []board.Tile{land(0, 0), land(2, 1)}},
		"special_tiles_with_element": {
			tiles: []board.Tile{{Position: boardtest.Position(t, 0, 0), Kind: boardtest.TileKind(t, "warp"), Element: boardtest.Element(t, "fire")}, {Position: boardtest.Position(t, 1, 0), Kind: boardtest.TileKind(t, "card_shop"), Element: boardtest.Element(t, "wind")}},
			want: []board.LayoutViolation{
				{Subject: board.SubjectTile, Index: 0, Part: board.PartElement, Reason: board.ReasonElementNotAllowed},
				{Subject: board.SubjectTile, Index: 1, Part: board.PartElement, Reason: board.ReasonElementNotAllowed},
			},
		},
		"pairs_of_distant_warps_and_bridges": {
			tiles: []board.Tile{
				boardtest.Tile(t, 0, 0, "warp", ""), boardtest.Tile(t, 2, 1, "warp", ""), boardtest.Tile(t, 1, 0, "bridge", ""), boardtest.Tile(t, 0, 1, "bridge", ""),
			},
			pairs: []board.Pair{boardtest.Pair(t, 2, 1, 0, 0), boardtest.Pair(t, 1, 0, 0, 1)},
		},
		"pair_end_a_without_tile": {
			tiles: []board.Tile{boardtest.Tile(t, 1, 0, "warp", "")},
			pairs: []board.Pair{boardtest.Pair(t, 0, 0, 1, 0)},
			want:  []board.LayoutViolation{{Subject: board.SubjectPair, Index: 0, Part: board.PartA, Reason: board.ReasonTileNotFound}},
		},
		"pair_end_b_without_tile": {
			tiles: []board.Tile{boardtest.Tile(t, 0, 0, "bridge", "")},
			pairs: []board.Pair{boardtest.Pair(t, 0, 0, 1, 0)},
			want:  []board.LayoutViolation{{Subject: board.SubjectPair, Index: 0, Part: board.PartB, Reason: board.ReasonTileNotFound}},
		},
		"pair_end_is_land": {
			tiles: []board.Tile{boardtest.Tile(t, 0, 0, "warp", ""), land(1, 0)},
			pairs: []board.Pair{boardtest.Pair(t, 0, 0, 1, 0)},
			want:  []board.LayoutViolation{{Subject: board.SubjectPair, Index: 0, Part: board.PartB, Reason: board.ReasonNotPairableTile}},
		},
		"pair_ends_are_facilities": {
			tiles: []board.Tile{boardtest.Tile(t, 0, 0, "sanctuary", ""), boardtest.Tile(t, 1, 0, "shrine", "")},
			pairs: []board.Pair{boardtest.Pair(t, 0, 0, 1, 0)},
			want: []board.LayoutViolation{
				{Subject: board.SubjectPair, Index: 0, Part: board.PartA, Reason: board.ReasonNotPairableTile},
				{Subject: board.SubjectPair, Index: 0, Part: board.PartB, Reason: board.ReasonNotPairableTile},
			},
		},
		"warp_paired_with_bridge": {
			tiles: []board.Tile{boardtest.Tile(t, 0, 0, "warp", ""), boardtest.Tile(t, 1, 0, "bridge", "")},
			pairs: []board.Pair{boardtest.Pair(t, 1, 0, 0, 0)},
			want:  []board.LayoutViolation{{Subject: board.SubjectPair, Index: 0, Part: board.PartWhole, Reason: board.ReasonMixedPairKinds}},
		},
		"tile_paired_with_itself": {
			tiles: []board.Tile{boardtest.Tile(t, 0, 0, "warp", "")},
			pairs: []board.Pair{boardtest.Pair(t, 0, 0, 0, 0)},
			want:  []board.LayoutViolation{{Subject: board.SubjectPair, Index: 0, Part: board.PartWhole, Reason: board.ReasonPairedWithSelf}},
		},
		"tile_in_two_pairs": {
			tiles: []board.Tile{boardtest.Tile(t, 0, 0, "warp", ""), boardtest.Tile(t, 1, 0, "warp", ""), boardtest.Tile(t, 2, 0, "warp", "")},
			pairs: []board.Pair{boardtest.Pair(t, 0, 0, 1, 0), boardtest.Pair(t, 2, 0, 0, 0)},
			want:  []board.LayoutViolation{{Subject: board.SubjectPair, Index: 1, Part: board.PartA, Reason: board.ReasonTileAlreadyPaired}},
		},
		"duplicated_pair_in_reverse_order": {
			tiles: []board.Tile{boardtest.Tile(t, 0, 0, "bridge", ""), boardtest.Tile(t, 2, 1, "bridge", "")},
			pairs: []board.Pair{boardtest.Pair(t, 0, 0, 2, 1), boardtest.Pair(t, 2, 1, 0, 0)},
			want:  []board.LayoutViolation{{Subject: board.SubjectPair, Index: 1, Part: board.PartWhole, Reason: board.ReasonDuplicatedPair}},
		},
		"land_without_element": {
			tiles: []board.Tile{land(0, 0), {Position: boardtest.Position(t, 1, 0), Kind: boardtest.TileKind(t, "land")}},
			want:  []board.LayoutViolation{{Subject: board.SubjectTile, Index: 1, Part: board.PartElement, Reason: board.ReasonElementRequired}},
		},
		"base_with_element": {
			tiles: []board.Tile{{Position: boardtest.Position(t, 0, 0), Kind: boardtest.TileKind(t, "base"), Element: boardtest.Element(t, "fire")}},
			want:  []board.LayoutViolation{{Subject: board.SubjectTile, Index: 0, Part: board.PartElement, Reason: board.ReasonElementNotAllowed}},
		},
		"checkpoint_with_element": {
			tiles: []board.Tile{{Position: boardtest.Position(t, 0, 0), Kind: boardtest.TileKind(t, "checkpoint"), Element: boardtest.Element(t, "multi")}},
			want:  []board.LayoutViolation{{Subject: board.SubjectTile, Index: 0, Part: board.PartElement, Reason: board.ReasonElementNotAllowed}},
		},
		"out_of_range_land_without_element": {
			tiles: []board.Tile{{Position: boardtest.Position(t, 3, 0), Kind: boardtest.TileKind(t, "land")}},
			want: []board.LayoutViolation{
				{Subject: board.SubjectTile, Index: 0, Part: board.PartX, Reason: board.ReasonOutOfRange},
				{Subject: board.SubjectTile, Index: 0, Part: board.PartElement, Reason: board.ReasonElementRequired},
			},
		},
		"x_out_of_range": {
			tiles: []board.Tile{land(0, 0), land(3, 0)},
			want:  []board.LayoutViolation{{Subject: board.SubjectTile, Index: 1, Part: board.PartX, Reason: board.ReasonOutOfRange}},
		},
		"x_and_y_out_of_range": {
			tiles: []board.Tile{land(3, 2)},
			want: []board.LayoutViolation{
				{Subject: board.SubjectTile, Index: 0, Part: board.PartX, Reason: board.ReasonOutOfRange},
				{Subject: board.SubjectTile, Index: 0, Part: board.PartY, Reason: board.ReasonOutOfRange},
			},
		},
		"duplicated_position": {
			tiles: []board.Tile{land(1, 1), boardtest.Tile(t, 1, 1, "base", ""), land(1, 1)},
			want: []board.LayoutViolation{
				{Subject: board.SubjectTile, Index: 1, Part: board.PartWhole, Reason: board.ReasonDuplicatedTile},
				{Subject: board.SubjectTile, Index: 2, Part: board.PartWhole, Reason: board.ReasonDuplicatedTile},
			},
		},
		"end_a_without_tile": {
			tiles:       []board.Tile{land(1, 0)},
			connections: []board.Connection{boardtest.Connection(t, 0, 0, 1, 0)},
			want:        []board.LayoutViolation{{Subject: board.SubjectConnection, Index: 0, Part: board.PartA, Reason: board.ReasonTileNotFound}},
		},
		"end_b_without_tile": {
			tiles:       []board.Tile{land(0, 0)},
			connections: []board.Connection{boardtest.Connection(t, 0, 0, 1, 0)},
			want:        []board.LayoutViolation{{Subject: board.SubjectConnection, Index: 0, Part: board.PartB, Reason: board.ReasonTileNotFound}},
		},
		"ends_outside_the_grid_without_tiles": {
			connections: []board.Connection{boardtest.Connection(t, 5, 5, 5, 6)},
			want: []board.LayoutViolation{
				{Subject: board.SubjectConnection, Index: 0, Part: board.PartA, Reason: board.ReasonTileNotFound},
				{Subject: board.SubjectConnection, Index: 0, Part: board.PartB, Reason: board.ReasonTileNotFound},
			},
		},
		"diagonal": {
			tiles:       []board.Tile{land(0, 0), land(1, 1)},
			connections: []board.Connection{boardtest.Connection(t, 0, 0, 1, 1)},
			want:        []board.LayoutViolation{{Subject: board.SubjectConnection, Index: 0, Part: board.PartWhole, Reason: board.ReasonNotAdjacent}},
		},
		"two_apart": {
			tiles:       []board.Tile{land(0, 0), land(2, 0)},
			connections: []board.Connection{boardtest.Connection(t, 0, 0, 2, 0)},
			want:        []board.LayoutViolation{{Subject: board.SubjectConnection, Index: 0, Part: board.PartWhole, Reason: board.ReasonNotAdjacent}},
		},
		"same_position_at_both_ends": {
			tiles:       []board.Tile{land(0, 0)},
			connections: []board.Connection{boardtest.Connection(t, 0, 0, 0, 0)},
			want:        []board.LayoutViolation{{Subject: board.SubjectConnection, Index: 0, Part: board.PartWhole, Reason: board.ReasonNotAdjacent}},
		},
		"duplicated_connection_in_reverse_order": {
			tiles:       []board.Tile{land(0, 0), land(1, 0)},
			connections: []board.Connection{boardtest.Connection(t, 0, 0, 1, 0), boardtest.Connection(t, 1, 0, 0, 0)},
			want:        []board.LayoutViolation{{Subject: board.SubjectConnection, Index: 1, Part: board.PartWhole, Reason: board.ReasonDuplicatedConnection}},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			require.Equal(t, tt.want, board.ValidateLayout(size, tt.tiles, tt.connections, tt.pairs))
		})
	}
}

func TestNewLayout_RejectsViolationsWithTheirList(t *testing.T) {
	size := boardtest.Size(t, 2, 2)

	_, err := board.NewLayout(size, []board.Tile{boardtest.Tile(t, 2, 0, "land", "fire")}, nil, nil)

	require.ErrorIs(t, err, board.ErrInvalidLayout)
	var invalid *board.InvalidLayoutError
	require.True(t, errors.As(err, &invalid))
	require.Equal(t, []board.LayoutViolation{{Subject: board.SubjectTile, Index: 0, Part: board.PartX, Reason: board.ReasonOutOfRange}}, invalid.Violations)
}

func TestLayout_ListsTilesByRowThenColumnAndConnectionsFromA(t *testing.T) {
	layout := boardtest.Layout(t, boardtest.Size(t, 3, 3),
		[]board.Tile{boardtest.Tile(t, 0, 1, "land", "fire"), boardtest.Tile(t, 2, 0, "land", "fire"), boardtest.Tile(t, 1, 0, "land", "fire"), boardtest.Tile(t, 1, 1, "land", "fire")},
		[]board.Connection{boardtest.Connection(t, 1, 1, 1, 0), boardtest.Connection(t, 1, 0, 2, 0), boardtest.Connection(t, 0, 1, 1, 1)})

	require.Equal(t, []board.Tile{
		boardtest.Tile(t, 1, 0, "land", "fire"), boardtest.Tile(t, 2, 0, "land", "fire"), boardtest.Tile(t, 0, 1, "land", "fire"), boardtest.Tile(t, 1, 1, "land", "fire"),
	}, layout.Tiles())
	require.Equal(t, []board.Connection{
		boardtest.Connection(t, 1, 0, 2, 0), boardtest.Connection(t, 1, 0, 1, 1), boardtest.Connection(t, 0, 1, 1, 1),
	}, layout.Connections())
}

func TestLayout_ListsPairsFromA(t *testing.T) {
	layout := boardtest.Layout(t, boardtest.Size(t, 3, 3),
		[]board.Tile{
			boardtest.Tile(t, 2, 2, "warp", ""), boardtest.Tile(t, 0, 0, "warp", ""), boardtest.Tile(t, 1, 0, "bridge", ""), boardtest.Tile(t, 0, 2, "bridge", ""),
		}, nil, boardtest.Pair(t, 0, 2, 1, 0), boardtest.Pair(t, 2, 2, 0, 0))

	require.Equal(t, []board.Pair{boardtest.Pair(t, 0, 0, 2, 2), boardtest.Pair(t, 1, 0, 0, 2)}, layout.Pairs())
}

func TestNewPair_PutsTheSmallerPositionFirst(t *testing.T) {
	pair := boardtest.Pair(t, 2, 1, 0, 0)

	require.Equal(t, boardtest.Position(t, 0, 0), pair.A)
	require.Equal(t, boardtest.Position(t, 2, 1), pair.B)
	require.Equal(t, pair, boardtest.Pair(t, 0, 0, 2, 1))
}

func TestNewConnection_PutsTheSmallerPositionFirst(t *testing.T) {
	connection := boardtest.Connection(t, 2, 1, 2, 0)

	require.Equal(t, boardtest.Position(t, 2, 0), connection.A)
	require.Equal(t, boardtest.Position(t, 2, 1), connection.B)
	require.Equal(t, connection, boardtest.Connection(t, 2, 0, 2, 1))
}

func TestReadiness_LeavesUnreachableEmptyUnlessExactlyOneBase(t *testing.T) {
	layout := boardtest.Layout(t, boardtest.Size(t, 3, 3),
		[]board.Tile{boardtest.Tile(t, 0, 0, "base", ""), boardtest.Tile(t, 1, 0, "base", ""), boardtest.Tile(t, 2, 2, "land", "fire")}, nil)

	require.Equal(t, board.Readiness{BasePositions: []board.Position{boardtest.Position(t, 0, 0), boardtest.Position(t, 1, 0)}}, layout.Readiness())
}

func TestReadiness_TracesConnectionsInEitherDirection(t *testing.T) {
	layout := boardtest.Layout(t, boardtest.Size(t, 3, 3),
		[]board.Tile{boardtest.Tile(t, 2, 2, "base", ""), boardtest.Tile(t, 1, 2, "land", "fire"), boardtest.Tile(t, 0, 2, "checkpoint", "")},
		[]board.Connection{boardtest.Connection(t, 0, 2, 1, 2), boardtest.Connection(t, 1, 2, 2, 2)})

	readiness := layout.Readiness()

	require.Equal(t, board.Readiness{BasePositions: []board.Position{boardtest.Position(t, 2, 2)}, CheckpointCount: 1}, readiness)
	require.Empty(t, readiness.Problems())
}

func TestReadiness_CountsPairsAsRoadsInEitherDirection(t *testing.T) {
	layout := boardtest.Layout(t, boardtest.Size(t, 5, 1),
		[]board.Tile{
			boardtest.Tile(t, 0, 0, "base", ""), boardtest.Tile(t, 1, 0, "warp", ""), boardtest.Tile(t, 2, 0, "checkpoint", ""), boardtest.Tile(t, 3, 0, "warp", ""),
		},
		[]board.Connection{boardtest.Connection(t, 0, 0, 1, 0)}, boardtest.Pair(t, 3, 0, 1, 0))

	readiness := layout.Readiness()

	// (2,0) は隣の (1,0)・(3,0) とつながっていないので、対で届く (3,0) だけが行ける
	require.Equal(t, []board.Position{boardtest.Position(t, 2, 0)}, readiness.UnreachableTiles)
	require.Empty(t, readiness.UnpairedTiles)
}

func TestReadiness_ListsUnpairedWarpsAndBridgesEvenWithoutExactlyOneBase(t *testing.T) {
	layout := boardtest.Layout(t, boardtest.Size(t, 4, 4),
		[]board.Tile{
			boardtest.Tile(t, 3, 1, "warp", ""), boardtest.Tile(t, 0, 2, "bridge", ""), boardtest.Tile(t, 1, 2, "bridge", ""), boardtest.Tile(t, 2, 3, "sanctuary", ""),
			boardtest.Tile(t, 0, 0, "warp", ""), boardtest.Tile(t, 1, 0, "warp", ""),
		}, nil, boardtest.Pair(t, 0, 2, 1, 2), boardtest.Pair(t, 0, 0, 1, 0))

	require.Equal(t, []board.Position{boardtest.Position(t, 3, 1)}, layout.Readiness().UnpairedTiles)
}

func TestReadiness_ListsProblemsInFixedOrderWithPositions(t *testing.T) {
	size := boardtest.Size(t, 4, 4)
	tests := map[string]struct {
		layout board.Layout
		want   []board.PublishProblem
	}{
		"empty": {layout: board.EmptyLayout(size), want: []board.PublishProblem{
			{Kind: board.PublishProblemBaseCount},
			{Kind: board.PublishProblemNoCheckpoint},
		}},
		"two_bases_without_checkpoint": {
			layout: boardtest.Layout(t, size,
				[]board.Tile{boardtest.Tile(t, 3, 1, "base", ""), boardtest.Tile(t, 0, 2, "base", "")}, nil),
			want: []board.PublishProblem{
				{Kind: board.PublishProblemBaseCount, Positions: []board.Position{boardtest.Position(t, 3, 1), boardtest.Position(t, 0, 2)}},
				{Kind: board.PublishProblemNoCheckpoint},
			},
		},
		"unreachable_after_exactly_one_base": {
			layout: boardtest.Layout(t, size,
				[]board.Tile{boardtest.Tile(t, 0, 0, "base", ""), boardtest.Tile(t, 1, 0, "checkpoint", ""), boardtest.Tile(t, 3, 3, "land", "fire")},
				[]board.Connection{boardtest.Connection(t, 0, 0, 1, 0)}),
			want: []board.PublishProblem{
				{Kind: board.PublishProblemUnreachableTiles, Positions: []board.Position{boardtest.Position(t, 3, 3)}},
			},
		},
		"unpaired_after_unreachable": {
			layout: boardtest.Layout(t, size,
				[]board.Tile{
					boardtest.Tile(t, 0, 0, "base", ""), boardtest.Tile(t, 1, 0, "checkpoint", ""), boardtest.Tile(t, 3, 3, "land", "fire"),
					boardtest.Tile(t, 1, 1, "warp", ""), boardtest.Tile(t, 0, 1, "bridge", ""),
				},
				[]board.Connection{boardtest.Connection(t, 0, 0, 1, 0), boardtest.Connection(t, 1, 0, 1, 1), boardtest.Connection(t, 0, 0, 0, 1)}),
			want: []board.PublishProblem{
				{Kind: board.PublishProblemUnreachableTiles, Positions: []board.Position{boardtest.Position(t, 3, 3)}},
				{Kind: board.PublishProblemUnpairedTiles, Positions: []board.Position{boardtest.Position(t, 0, 1), boardtest.Position(t, 1, 1)}},
			},
		},
		"unpaired_without_base_comes_last": {
			layout: boardtest.Layout(t, size,
				[]board.Tile{boardtest.Tile(t, 2, 2, "bridge", "")}, nil),
			want: []board.PublishProblem{
				{Kind: board.PublishProblemBaseCount},
				{Kind: board.PublishProblemNoCheckpoint},
				{Kind: board.PublishProblemUnpairedTiles, Positions: []board.Position{boardtest.Position(t, 2, 2)}},
			},
		},
		"pairs_and_facilities_without_problems": {
			layout: boardtest.Layout(t, size,
				[]board.Tile{
					boardtest.Tile(t, 0, 0, "base", ""), boardtest.Tile(t, 1, 0, "checkpoint", ""), boardtest.Tile(t, 2, 0, "warp", ""), boardtest.Tile(t, 3, 3, "warp", ""),
					boardtest.Tile(t, 3, 0, "shrine", ""),
				},
				[]board.Connection{boardtest.Connection(t, 0, 0, 1, 0), boardtest.Connection(t, 1, 0, 2, 0), boardtest.Connection(t, 2, 0, 3, 0)}, boardtest.Pair(t, 2, 0, 3, 3)),
		},
		"dead_ends_and_many_checkpoints_without_problems": {
			layout: boardtest.Layout(t, size,
				[]board.Tile{boardtest.Tile(t, 1, 1, "base", ""), boardtest.Tile(t, 1, 0, "checkpoint", ""), boardtest.Tile(t, 0, 1, "checkpoint", ""), boardtest.Tile(t, 2, 1, "land", "fire")},
				[]board.Connection{boardtest.Connection(t, 1, 1, 1, 0), boardtest.Connection(t, 1, 1, 0, 1), boardtest.Connection(t, 1, 1, 2, 1)}),
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			require.Equal(t, tt.want, tt.layout.Readiness().Problems())
		})
	}
}

func TestNewLandElement_AcceptsTheSixElements(t *testing.T) {
	for _, value := range []string{"fire", "earth", "water", "wind", "neutral", "multi"} {
		element, err := board.NewLandElement(value)

		require.NoError(t, err)
		require.Equal(t, value, element.String())
	}
}

func TestNewLandElement_RejectsUnknown(t *testing.T) {
	_, err := board.NewLandElement("light")

	require.ErrorIs(t, err, board.ErrLandElementUnknown)
}
