package board_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board/boardtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
)

func TestDecideRegister_MakesAnEmptyDraftOfTheDefaultSizeWithTheName(t *testing.T) {
	f := newFixture(t)

	events := f.draft(t)

	require.Equal(t, []domain.Event{
		&board.RegisteredEvent{
			EventMeta:              domain.NewEventMeta(changedAt),
			BoardID:                f.id,
			PublicID:               publicID,
			Name:                   boardtest.Name(t, "草原"),
			Width:                  boardtest.Width(t, 8),
			Height:                 boardtest.Height(t, 8),
			DefaultRules:           initialDefaultRules(t),
			RegisteredByOperatorID: f.operatorID,
		},
	}, events)
	require.Equal(t, board.EmptyLayout(boardtest.Size(t, 8, 8)), f.layout(t, events...))
	require.Equal(t, initialDefaultRules(t), f.defaultRules(t, events...))
	require.Equal(t, master.AvailabilityAvailable, f.availability(t, events...))
}

// 登録のイベントは、レイアウト・既定のルール・ライフサイクルの状態・使用可否のタグと、名簿のタグを書く
func TestDecideRegister_WritesTheSpecLifecycleAvailabilityAndNameTags(t *testing.T) {
	f := newFixture(t)

	events := f.draft(t)

	require.Equal(t, []domain.Tag{
		board.LayoutSpecTag(f.id),
		board.DefaultRulesSpecTag(f.id),
		board.LifecycleTag(f.id),
		board.AvailabilityTag(f.id),
		board.NameTag(boardtest.Name(t, "草原")),
		board.NameOwnerTag(f.id),
	}, events[0].WriteTags())
}

// 既定の 8×8 が範囲の外なら、範囲の中に収める
func TestDecideRegister_ClampsTheDefaultSizeIntoTheRange(t *testing.T) {
	tests := map[string]struct {
		minSize, maxSize int
		want             int
	}{
		"inside_range":      {minSize: 1, maxSize: 32, want: 8},
		"min_above_default": {minSize: 10, maxSize: 32, want: 10},
		"max_below_default": {minSize: 1, maxSize: 5, want: 5},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.rules = boardtest.SizeRange(t, tt.minSize, tt.maxSize)

			size := f.layout(t, f.draft(t)...).Size()

			require.Equal(t, tt.want, size.Width.Int())
			require.Equal(t, tt.want, size.Height.Int())
		})
	}
}

// 発行した ID のボードがもう登録されている・削除されているのは、ID の使い回し（コードの誤り）
func TestDecideRegister_RejectsWhenAlreadyRegisteredOrDeleted(t *testing.T) {
	tests := map[string]func(f fixture, t *testing.T) []domain.Event{
		"registered": fixture.draft,
		"deleted":    fixture.deleted,
	}
	for name, history := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)

			err := decideError(t, f.registerCommand(t, "砂漠"), history(f, t)...)

			require.ErrorIs(t, err, board.ErrInvalidBoardState)
		})
	}
}

// 名前は状態によらずすべてのボードの中で一意で、正規化した名前で比べる
func TestDecideRegister_RejectsNameInUse(t *testing.T) {
	f := newFixture(t)
	other := f.other(t, 31)

	err := decideError(t, other.registerCommand(t, "ＡＢＣ"), f.register(t, "abc")...)

	require.ErrorIs(t, err, board.ErrNameAlreadyRegistered)
}
