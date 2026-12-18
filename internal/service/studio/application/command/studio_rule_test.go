package command_test

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/studiorule"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/eventstore"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/identifier"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb/rdbtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/command"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/input"
)

func TestStudioRuleHandler_RegisterStartsWithTheDefaultSpec(t *testing.T) {
	ctx := rdbtest.Tx(t)
	handler, store := newStudioRuleHandler(t, ctx)
	name := uniqueRulesName()

	registered, err := handler.Register(ctx, name)

	require.NoError(t, err)
	studioRuleID := studioRuleIDByName(t, ctx, store, name)
	state, _ := loadStudioRule(t, ctx, store, studiorule.ChangeBoardSpecCommand{StudioRuleID: studioRuleID})
	publicID, err := identifier.New(loadRegistry(t, ctx), studiorule.NewID).PublicID(ctx, studioRuleID)
	require.NoError(t, err)
	require.Equal(t, registered.ID, publicID)
	require.Equal(t, studiorule.DefaultBoardSpec(), state.Spec)
	require.Positive(t, registered.Revision)
}

func TestStudioRuleHandler_RegisterRejectsNameAlreadyInUse(t *testing.T) {
	ctx := rdbtest.Tx(t)
	handler, _ := newStudioRuleHandler(t, ctx)
	name := uniqueRulesName()
	_, err := handler.Register(ctx, name)
	require.NoError(t, err)

	_, registerErr := handler.Register(ctx, strings.ToUpper(name))

	require.ErrorIs(t, registerErr, command.ErrStudioRuleNameAlreadyInUse)
}

func TestStudioRuleHandler_RegisterRejectsInvalidName(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  []input.Error
	}{
		{name: "blank_name", input: " ", want: []input.Error{&input.Required{Field: "name"}}},
		{
			name:  "too_long_name",
			input: strings.Repeat("あ", studiorule.MaxNameLength+1),
			want:  []input.Error{&input.TooLong{Field: "name", Max: studiorule.MaxNameLength}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := rdbtest.Tx(t)
			handler, _ := newStudioRuleHandler(t, ctx)

			_, err := handler.Register(ctx, tt.input)

			invalid, ok := input.AsErrors(err)
			require.True(t, ok)
			require.Equal(t, tt.want, []input.Error(invalid))
		})
	}
}

func TestStudioRuleHandler_ChangeBoardSpecSavesTheSpec(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	handler, store := newStudioRuleHandler(t, ctx)
	name := uniqueRulesName()
	registered, err := handler.Register(ctx, name)
	require.NoError(t, err)

	changed, err := handler.ChangeBoardSpec(ctx, registered.ID, registered.Revision, command.StudioRuleBoardSpecInput{MinSize: 4, MaxSize: 16})

	require.NoError(t, err)
	state, position := loadStudioRule(t, ctx, store, studiorule.ChangeBoardSpecCommand{StudioRuleID: studioRuleIDByName(t, ctx, store, name)})
	require.Equal(t, 4, state.Spec.Size.MinSize.Int())
	require.Equal(t, 16, state.Spec.Size.MaxSize.Int())
	require.Equal(t, position, changed.Revision)
}

func TestStudioRuleHandler_ChangeBoardSpecRejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name    string
		minSize int
		maxSize int
		want    []input.Error
	}{
		{
			name:    "sizes_below_one",
			minSize: 0,
			maxSize: 0,
			want:    []input.Error{&input.TooSmall{Field: "minSize", Min: 1}, &input.TooSmall{Field: "maxSize", Min: 1}},
		},
		{
			name:    "max_size_below_min_size",
			minSize: 5,
			maxSize: 4,
			want:    []input.Error{&input.LessThan{Field: "maxSize", Than: "minSize"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := operatorContext(t, rdbtest.Tx(t))
			handler, _ := newStudioRuleHandler(t, ctx)
			registered, err := handler.Register(ctx, uniqueRulesName())
			require.NoError(t, err)

			_, changeErr := handler.ChangeBoardSpec(ctx, registered.ID, registered.Revision, command.StudioRuleBoardSpecInput{MinSize: tt.minSize, MaxSize: tt.maxSize})

			invalid, ok := input.AsErrors(changeErr)
			require.True(t, ok)
			require.Equal(t, tt.want, []input.Error(invalid))
		})
	}
}

// 下限と上限が同じ（1 つの大きさだけ）でもよい
func TestStudioRuleHandler_ChangeBoardSpecAcceptsEqualSizes(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	handler, _ := newStudioRuleHandler(t, ctx)
	registered, err := handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)

	_, err = handler.ChangeBoardSpec(ctx, registered.ID, registered.Revision, command.StudioRuleBoardSpecInput{MinSize: 8, MaxSize: 8})

	require.NoError(t, err)
}

func TestStudioRuleHandler_ChangeBoardSpecRejectsStaleRevision(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	handler, _ := newStudioRuleHandler(t, ctx)
	registered, err := handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)
	_, err = handler.ChangeBoardSpec(ctx, registered.ID, registered.Revision, command.StudioRuleBoardSpecInput{MinSize: 4, MaxSize: 16})
	require.NoError(t, err)

	_, staleErr := handler.ChangeBoardSpec(ctx, registered.ID, registered.Revision, command.StudioRuleBoardSpecInput{MinSize: 2, MaxSize: 16})

	require.ErrorIs(t, staleErr, command.ErrRevisionConflict)
}

func TestStudioRuleHandler_ChangeBoardSpecRejectsUnknownRule(t *testing.T) {
	ctx := operatorContext(t, rdbtest.Tx(t))
	handler, _ := newStudioRuleHandler(t, ctx)

	_, err := handler.ChangeBoardSpec(ctx, uuid.New(), 0, command.StudioRuleBoardSpecInput{MinSize: 4, MaxSize: 16})

	require.ErrorIs(t, err, command.ErrStudioRuleNotFound)
}

func TestStudioRuleHandler_RegisterInitialOnlyWhenNoRulesWereRegistered(t *testing.T) {
	// ルールが 1 つも無い DB を前提にするので、ほかのテストの行が無い DB で確かめる
	db, _ := rdbtest.NewDatabase(t)
	ctx := rdb.WithDB(t.Context(), db)
	handler, store := newStudioRuleHandler(t, ctx)

	first, err := handler.RegisterInitial(ctx)
	require.NoError(t, err)
	second, err := handler.RegisterInitial(ctx)

	require.NoError(t, err)
	require.True(t, first)
	require.False(t, second)
	state, _ := loadStudioRule(t, ctx, store, studiorule.ChangeBoardSpecCommand{StudioRuleID: studioRuleIDByName(t, ctx, store, domain.DefaultName)})
	require.Equal(t, studiorule.DefaultBoardSpec(), state.Spec)
}

func TestStudioRuleHandler_RegisterInitialSkipsWhenAnyRulesWereRegistered(t *testing.T) {
	db, _ := rdbtest.NewDatabase(t)
	ctx := rdb.WithDB(t.Context(), db)
	handler, _ := newStudioRuleHandler(t, ctx)
	_, err := handler.Register(ctx, uniqueRulesName())
	require.NoError(t, err)

	registered, err := handler.RegisterInitial(ctx)

	require.NoError(t, err)
	require.False(t, registered)
}

func TestStudioRuleHandler_RegisterInitialConcurrentlyRegistersOnce(t *testing.T) {
	db, _ := rdbtest.NewDatabase(t)
	ctx := rdb.WithDB(t.Context(), db)
	handler, _ := newStudioRuleHandler(t, ctx)

	const starts = 2
	registered := make([]bool, starts)
	errs := make([]error, starts)
	var wg sync.WaitGroup
	for i := range starts {
		wg.Go(func() {
			registered[i], errs[i] = handler.RegisterInitial(ctx)
		})
	}
	wg.Wait()

	for _, err := range errs {
		require.NoError(t, err)
	}
	count := 0
	for _, r := range registered {
		if r {
			count++
		}
	}
	require.Equal(t, 1, count)
}

func TestStudioRuleHandler_GetDefaultReadsTheBoardSpecOfTheRuleNamedDefault(t *testing.T) {
	// 「デフォルト」の有無を前提にするので、ほかのテストの行が無い DB で確かめる
	db, _ := rdbtest.NewDatabase(t)
	ctx := operatorContext(t, rdb.WithDB(t.Context(), db))
	handler, store := newStudioRuleHandler(t, ctx)
	_, missingErr := handler.GetDefault(ctx)
	_, err := handler.RegisterInitial(ctx)
	require.NoError(t, err)
	studioRuleID := studioRuleIDByName(t, ctx, store, domain.DefaultName)
	publicID, err := identifier.New(loadRegistry(t, ctx), studiorule.NewID).PublicID(ctx, studioRuleID)
	require.NoError(t, err)
	_, position := loadStudioRule(t, ctx, store, studiorule.ChangeBoardSpecCommand{StudioRuleID: studioRuleID})
	_, err = handler.ChangeBoardSpec(ctx, publicID, position, command.StudioRuleBoardSpecInput{MinSize: 4, MaxSize: 16})
	require.NoError(t, err)

	spec, err := handler.GetDefault(ctx)

	require.ErrorIs(t, missingErr, command.ErrDefaultStudioRuleNotFound)
	require.NoError(t, err)
	require.Equal(t, 4, spec.Size.MinSize.Int())
	require.Equal(t, 16, spec.Size.MaxSize.Int())
}

func newStudioRuleHandler(t *testing.T, ctx context.Context) (*command.StudioRuleHandler, domain.EventStore) {
	t.Helper()
	registry := loadRegistry(t, ctx)
	store, err := eventstore.New(registry, studiorule.Types())
	require.NoError(t, err)
	return command.NewStudioRuleHandler(store, identifier.New(registry, studiorule.NewID), time.Now), store
}

func studioRuleIDByName(t *testing.T, ctx context.Context, store domain.EventStore, nameValue string) studiorule.ID {
	t.Helper()
	name, err := studiorule.NewName(nameValue)
	require.NoError(t, err)
	loaded, err := store.Load(ctx, studiorule.NameTag(name))
	require.NoError(t, err)
	state, err := studiorule.EvolveNameUser(name, loaded)
	require.NoError(t, err)
	require.True(t, state.Used)
	return state.StudioRuleID
}

// コマンドと同じく、コマンドが読むタグで読んで State と、画面の revision と比べる位置を返す
func loadStudioRule[S any](t *testing.T, ctx context.Context, store domain.EventStore, command domain.Command[S]) (S, int64) {
	t.Helper()
	loaded, loadErr := store.Load(ctx, slices.Concat(command.RevisionTags(), command.ReferenceTags())...)
	require.NoError(t, loadErr)
	state, evolveErr := command.Evolve(loaded)
	require.NoError(t, evolveErr)
	return state, domain.LastPositionOf(command.RevisionTags(), loaded)
}
