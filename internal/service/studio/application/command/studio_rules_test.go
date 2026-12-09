package command_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/studiorules"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domaindef"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/eventstore"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/identifier"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb/rdbtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/command"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/input"
)

func TestStudioRulesHandler_RegisterSavesRulesUnderTheName(t *testing.T) {
	ctx := rdbtest.Tx(t)
	handler, store := newStudioRulesHandler(t, ctx)
	name := uniqueRulesName()

	publicID, err := handler.Register(ctx, name, command.StudioRulesValuesInput{BoardMinSize: 1, BoardMaxSize: 32})

	require.NoError(t, err)
	state := loadStudioRulesByName(t, ctx, store, name)
	require.Equal(t, publicID, state.PublicID)
	require.Equal(t, studiorules.Defaults(), state.Rules)
}

func TestStudioRulesHandler_RegisterRejectsNameAlreadyInUse(t *testing.T) {
	ctx := rdbtest.Tx(t)
	handler, _ := newStudioRulesHandler(t, ctx)
	name := uniqueRulesName()
	values := command.StudioRulesValuesInput{BoardMinSize: 1, BoardMaxSize: 32}
	_, err := handler.Register(ctx, name, values)
	require.NoError(t, err)

	_, registerErr := handler.Register(ctx, strings.ToUpper(name), values)

	require.ErrorIs(t, registerErr, command.ErrStudioRulesNameAlreadyInUse)
}

func TestStudioRulesHandler_RegisterRejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		minSize int
		maxSize int
		want    []input.Error
	}{
		{
			name:    "blank_name",
			input:   " ",
			minSize: 1,
			maxSize: 32,
			want:    []input.Error{&input.Required{Field: "name"}},
		},
		{
			name:    "too_long_name",
			input:   strings.Repeat("あ", studiorules.MaxNameLength+1),
			minSize: 1,
			maxSize: 32,
			want:    []input.Error{&input.TooLong{Field: "name", Max: studiorules.MaxNameLength}},
		},
		{
			name:    "sizes_below_one",
			input:   "ok",
			minSize: 0,
			maxSize: 0,
			want: []input.Error{
				&input.TooSmall{Field: "board.minSize", Min: 1},
				&input.TooSmall{Field: "board.maxSize", Min: 1},
			},
		},
		{
			name:    "max_size_below_min_size",
			input:   "ok",
			minSize: 5,
			maxSize: 4,
			want:    []input.Error{&input.LessThan{Field: "board.maxSize", Than: "board.minSize"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := rdbtest.Tx(t)
			handler, _ := newStudioRulesHandler(t, ctx)

			_, err := handler.Register(ctx, tt.input, command.StudioRulesValuesInput{BoardMinSize: tt.minSize, BoardMaxSize: tt.maxSize})

			invalid, ok := input.AsErrors(err)
			require.True(t, ok)
			require.Equal(t, tt.want, []input.Error(invalid))
		})
	}
}

// 下限と上限が同じ（1 つの大きさだけ）でも登録できる
func TestStudioRulesHandler_RegisterAcceptsEqualSizes(t *testing.T) {
	ctx := rdbtest.Tx(t)
	handler, _ := newStudioRulesHandler(t, ctx)

	_, err := handler.Register(ctx, uniqueRulesName(), command.StudioRulesValuesInput{BoardMinSize: 8, BoardMaxSize: 8})

	require.NoError(t, err)
}

func TestStudioRulesHandler_RegisterInitialOnlyWhenNoRulesWereRegistered(t *testing.T) {
	// ルールが 1 つも無い DB を前提にするので、ほかのテストの行が無い DB で確かめる
	db, _ := rdbtest.NewDatabase(t)
	ctx := rdb.WithDB(t.Context(), db)
	handler, store := newStudioRulesHandler(t, ctx)

	first, err := handler.RegisterInitial(ctx)
	require.NoError(t, err)
	second, err := handler.RegisterInitial(ctx)

	require.NoError(t, err)
	require.True(t, first)
	require.False(t, second)
	state := loadStudioRulesByName(t, ctx, store, studiorules.DefaultName)
	require.Equal(t, studiorules.Defaults(), state.Rules)
}

func TestStudioRulesHandler_RegisterInitialSkipsWhenAnyRulesWereRegistered(t *testing.T) {
	db, _ := rdbtest.NewDatabase(t)
	ctx := rdb.WithDB(t.Context(), db)
	handler, _ := newStudioRulesHandler(t, ctx)
	_, err := handler.Register(ctx, uniqueRulesName(), command.StudioRulesValuesInput{BoardMinSize: 1, BoardMaxSize: 32})
	require.NoError(t, err)

	registered, err := handler.RegisterInitial(ctx)

	require.NoError(t, err)
	require.False(t, registered)
}

func TestStudioRulesHandler_RegisterInitialConcurrentlyRegistersOnce(t *testing.T) {
	db, _ := rdbtest.NewDatabase(t)
	ctx := rdb.WithDB(t.Context(), db)
	handler, _ := newStudioRulesHandler(t, ctx)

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

func newStudioRulesHandler(t *testing.T, ctx context.Context) (*command.StudioRulesHandler, domain.EventStore) {
	t.Helper()
	registry, err := domaindef.Load(ctx)
	require.NoError(t, err)
	store, err := eventstore.New(registry, studiorules.Types())
	require.NoError(t, err)
	return command.NewStudioRulesHandler(store, identifier.New(registry, studiorules.NewID), time.Now), store
}

func loadStudioRulesByName(t *testing.T, ctx context.Context, store domain.EventStore, nameValue string) studiorules.StudioRules {
	t.Helper()
	name, err := studiorules.NewName(nameValue)
	require.NoError(t, err)
	namesLoaded, err := store.Load(ctx, studiorules.StudioRulesNameTag(name))
	require.NoError(t, err)
	names, err := studiorules.EvolveStudioRulesName(name, namesLoaded)
	require.NoError(t, err)
	studioRulesID, ok := names.Users[domain.NormalizeName(nameValue)]
	require.True(t, ok)
	rulesLoaded, err := store.Load(ctx, studiorules.StudioRulesTag(studioRulesID))
	require.NoError(t, err)
	state, err := studiorules.EvolveStudioRules(studiorules.StudioRulesInitialState(studioRulesID), rulesLoaded)
	require.NoError(t, err)
	registered, ok := state.(studiorules.StudioRules)
	require.True(t, ok)
	return registered
}
