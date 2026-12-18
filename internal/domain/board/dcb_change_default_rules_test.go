package board_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board/boardtest"
)

func TestDecideChangeDefaultRules_ReplacesAllValues(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)
	rules := boardtest.DefaultRules(t, 5000, 0, 200, 50, 12, 2, 8, 100, 40)

	events := f.changeDefaultRules(t, rules, history...)

	require.Equal(t, []domain.Event{&board.DefaultRulesChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), BoardID: f.id, DefaultRules: rules, ChangedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{board.DefaultRulesSpecTag(f.id)}, events[0].WriteTags())
	require.Equal(t, rules, f.defaultRules(t, then(history, events)...))
}

// 画面で見た revision を古くしないため
func TestDecideChangeDefaultRules_EmitsNothingWhenNothingChanges(t *testing.T) {
	f := newFixture(t)

	events := f.changeDefaultRules(t, initialDefaultRules(t), f.draft(t)...)

	require.Empty(t, events)
}

// 既定のルールの変更は、自分の既定のルールのタグとライフサイクルだけを読む（レイアウトの変更と互いの revision を古くしない）
func TestChangeDefaultRulesCommand_ReadsOnlyItsOwnSpecAndLifecycle(t *testing.T) {
	f := newFixture(t)

	tags := f.changeDefaultRulesCommand(initialDefaultRules(t)).RevisionTags()

	require.ElementsMatch(t, []domain.Tag{board.DefaultRulesSpecTag(f.id), board.LifecycleTag(f.id)}, tags)
}

func TestDecideChangeDefaultRules_RejectsUnregisteredAndDeleted(t *testing.T) {
	tests := map[string]struct {
		history func(f fixture, t *testing.T) []domain.Event
		want    error
	}{
		"unregistered": {history: unregistered, want: board.ErrBoardNotFound},
		"deleted":      {history: fixture.deleted, want: board.ErrBoardDeleted},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)

			err := decideError(t, f.changeDefaultRulesCommand(initialDefaultRules(t)), tt.history(f, t)...)

			require.ErrorIs(t, err, tt.want)
		})
	}
}

// 値を決めたのは登録のときで、定数を変えても過去のボードの値が変わらないことを、登録のイベントの値で確かめる
func TestEvolveChangeDefaultRules_KeepsTheRegisteredDefaultRules(t *testing.T) {
	f := newFixture(t)
	rules := boardtest.DefaultRules(t, 9999, 1, 2, 3, 4, 5, 6, 100, 20)
	event := &board.RegisteredEvent{
		EventMeta: domain.NewEventMeta(registeredAt), BoardID: f.id, PublicID: publicID, Width: boardtest.Width(t, 8), Height: boardtest.Height(t, 8),
		DefaultRules: rules, RegisteredByOperatorID: f.operatorID,
	}

	require.Equal(t, rules, f.defaultRules(t, event))
}
