package board_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board/boardtest"
)

func TestDecideBoardRegister_MakesAnEmptyDraftOfTheDefaultSize(t *testing.T) {
	f := newFixture(t)

	events := f.registerEvents(t)

	require.Equal(t, []domain.Event{&board.BoardRegisteredEvent{
		EventMeta: domain.NewEventMeta(registeredAt), BoardID: f.id, PublicID: publicID, Width: boardtest.Width(t, 8), Height: boardtest.Height(t, 8),
		DefaultRules: initialDefaultRules(t), RegisteredByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{board.BoardLayoutSpecTag(f.id), board.BoardDefaultRulesSpecTag(f.id), board.BoardLifecycleTag(f.id)}, events[0].Tags())
	layoutVersions := domain.Versions{board.BoardLayoutSpecTag(f.id): 1}
	rulesVersions := domain.Versions{board.BoardDefaultRulesSpecTag(f.id): 1}
	lifecycleVersions := domain.Versions{board.BoardLifecycleTag(f.id): 1}
	require.Equal(t, board.BoardLayout{
		ID: f.id, PublicID: publicID, Layout: board.EmptyLayout(boardtest.Size(t, 8, 8)), Versions: layoutVersions, Position: 1,
	}, f.layoutBoundary(t))
	require.Equal(t, board.BoardDefaultRules{
		ID: f.id, DefaultRules: initialDefaultRules(t), Versions: rulesVersions, Position: 1,
	}, f.defaultRulesBoundary(t))
	require.Equal(t, board.BoardLifecycle{
		ID: f.id, Status: board.StatusDraft, Versions: lifecycleVersions, Position: 1,
	}, f.draftLifecycle(t))
}

// 既定の 8×8 が範囲の外なら、範囲の中に収める
func TestDecideBoardRegister_ClampsTheDefaultSizeIntoTheRange(t *testing.T) {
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

			size := layoutOf(t, f.layoutBoundary(t)).Size()

			require.Equal(t, tt.want, size.Width.Int())
			require.Equal(t, tt.want, size.Height.Int())
		})
	}
}

func TestDecideBoardRegister_RejectsWhenAlreadyRegistered(t *testing.T) {
	f := newFixture(t)

	_, err := board.DecideBoardRegister(f.layoutBoundary(t), f.registerCommand(), changedAt)

	require.ErrorIs(t, err, board.ErrInvalidBoardState)
}

// 範囲は書くときにだけ確かめ、保存済みのイベントを読み直すときは確かめない（範囲を後で下げても読めるように）
func TestEvolveBoardLayout_KeepsTheRegisteredSizeOutsideTheCurrentRange(t *testing.T) {
	f := newFixture(t)
	event := &board.BoardRegisteredEvent{
		EventMeta: domain.NewEventMeta(registeredAt), BoardID: f.id, PublicID: publicID, Width: boardtest.Width(t, 33), Height: boardtest.Height(t, 8),
		DefaultRules: initialDefaultRules(t), RegisteredByOperatorID: f.operatorID,
	}

	state, err := board.EvolveBoardLayout(board.BoardLayoutInitialState(f.id), recordedEvents(domain.Versions{}, 1, event))

	require.NoError(t, err)
	require.Equal(t, 33, layoutOf(t, state).Size().Width.Int())
}

// 値を決めたのは登録のときで、定数を変えても過去のボードの値が変わらないことを、登録のイベントの値で確かめる
func TestEvolveBoardDefaultRules_KeepsTheRegisteredDefaultRules(t *testing.T) {
	f := newFixture(t)
	rules := boardtest.DefaultRules(t, 9999, 1, 2, 3, 4, 5, 6, 100, 20)
	event := &board.BoardRegisteredEvent{
		EventMeta: domain.NewEventMeta(registeredAt), BoardID: f.id, PublicID: publicID, Width: boardtest.Width(t, 8), Height: boardtest.Height(t, 8),
		DefaultRules: rules, RegisteredByOperatorID: f.operatorID,
	}

	state, err := board.EvolveBoardDefaultRules(board.BoardDefaultRulesInitialState(f.id), recordedEvents(domain.Versions{}, 1, event))

	require.NoError(t, err)
	require.Equal(t, rules, defaultRulesOf(t, state))
}

func TestDecideBoardChangeDefaultRules_ReplacesAllValues(t *testing.T) {
	f := newFixture(t)
	rules := boardtest.DefaultRules(t, 5000, 0, 200, 50, 12, 2, 8, 100, 40)

	state, events := apply(t, f.defaultRulesBoundary(t), board.DecideBoardChangeDefaultRules, board.BoardChangeDefaultRulesCommand{DefaultRules: rules, ChangedByOperatorID: f.operatorID})

	require.Equal(t, []domain.Event{&board.BoardDefaultRulesChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), BoardID: f.id, DefaultRules: rules, ChangedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{board.BoardDefaultRulesSpecTag(f.id)}, events[0].Tags())
	require.Equal(t, rules, defaultRulesOf(t, state))
}

// 画面で見た revision を古くしないため
func TestDecideBoard_EmitsNothingWhenNothingChanges(t *testing.T) {
	f := newFixture(t)
	withLine := f.withLayout(t, lineLayout(t))
	tests := map[string]func() ([]domain.Event, error){
		"same_layout": func() ([]domain.Event, error) {
			return board.DecideBoardChangeLayout(withLine, f.changeLayoutCommand(lineLayout(t)), changedAt)
		},
		"same_layout_built_in_other_order": func() ([]domain.Event, error) {
			layout := boardtest.Layout(t, boardtest.Size(t, 3, 3),
				[]board.Tile{boardtest.Tile(t, 2, 0, "checkpoint", ""), boardtest.Tile(t, 1, 0, "land", "fire"), boardtest.Tile(t, 0, 0, "base", "")},
				[]board.Connection{boardtest.Connection(t, 2, 0, 1, 0), boardtest.Connection(t, 1, 0, 0, 0)})
			return board.DecideBoardChangeLayout(withLine, f.changeLayoutCommand(layout), changedAt)
		},
		"empty_layout_of_same_size": func() ([]domain.Event, error) {
			return board.DecideBoardChangeLayout(f.layoutBoundary(t), f.changeLayoutCommand(board.EmptyLayout(boardtest.Size(t, 8, 8))), changedAt)
		},
		"same_default_rules": func() ([]domain.Event, error) {
			return board.DecideBoardChangeDefaultRules(f.defaultRulesBoundary(t), board.BoardChangeDefaultRulesCommand{DefaultRules: initialDefaultRules(t)}, changedAt)
		},
		"publish_published": func() ([]domain.Event, error) {
			return board.DecideBoardPublish(f.publishedLifecycle(t), board.BoardPublishCommand{}, changedAt)
		},
		"retire_retired": func() ([]domain.Event, error) {
			return board.DecideBoardRetire(f.retiredLifecycle(t), board.BoardRetireCommand{}, changedAt)
		},
	}
	for name, decide := range tests {
		t.Run(name, func(t *testing.T) {
			events, err := decide()

			require.NoError(t, err)
			require.Empty(t, events)
		})
	}
}

func TestDecideBoardChangeLayout_EmitsTheDifferenceInOrder(t *testing.T) {
	f := newFixture(t)
	before := boardtest.Layout(t, boardtest.Size(t, 3, 3),
		[]board.Tile{boardtest.Tile(t, 0, 0, "base", ""), boardtest.Tile(t, 1, 0, "land", "fire"), boardtest.Tile(t, 2, 0, "land", "fire"), boardtest.Tile(t, 0, 1, "land", "fire")},
		[]board.Connection{boardtest.Connection(t, 0, 0, 1, 0), boardtest.Connection(t, 1, 0, 2, 0), boardtest.Connection(t, 0, 0, 0, 1)})
	// (2,0) を消して (2,1)・(1,1) を置き、(1,0) をチェックポイントにし、(0,1)-(1,1) をつなぐ。(0,0)-(0,1) は外す
	after := boardtest.Layout(t, boardtest.Size(t, 4, 3),
		[]board.Tile{boardtest.Tile(t, 0, 0, "base", ""), boardtest.Tile(t, 1, 0, "checkpoint", ""), boardtest.Tile(t, 0, 1, "land", "fire"), boardtest.Tile(t, 2, 1, "land", "fire"), boardtest.Tile(t, 1, 1, "land", "fire")},
		[]board.Connection{boardtest.Connection(t, 0, 0, 1, 0), boardtest.Connection(t, 1, 1, 2, 1), boardtest.Connection(t, 0, 1, 1, 1)})

	state, events := apply(t, f.withLayout(t, before), board.DecideBoardChangeLayout, f.changeLayoutCommand(after))

	require.Equal(t, []domain.Event{&board.BoardLayoutChangedEvent{
		EventMeta:           domain.NewEventMeta(changedAt),
		BoardID:             f.id,
		Size:                boardtest.Size(t, 4, 3),
		PlacedTiles:         []board.Tile{boardtest.Tile(t, 1, 1, "land", "fire"), boardtest.Tile(t, 2, 1, "land", "fire")},
		RemovedTiles:        []board.Position{boardtest.Position(t, 2, 0)},
		ChangedTiles:        []board.Tile{boardtest.Tile(t, 1, 0, "checkpoint", "")},
		Connected:           []board.Connection{boardtest.Connection(t, 0, 1, 1, 1), boardtest.Connection(t, 1, 1, 2, 1)},
		Disconnected:        []board.Connection{boardtest.Connection(t, 0, 0, 0, 1), boardtest.Connection(t, 1, 0, 2, 0)},
		Paired:              []board.Pair{},
		Unpaired:            []board.Pair{},
		ChangedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{board.BoardLayoutSpecTag(f.id)}, events[0].Tags())
	require.Equal(t, after, layoutOf(t, state))
}

func TestDecideBoardChangeLayout_EmitsAChangedTileWhenOnlyTheElementChanges(t *testing.T) {
	f := newFixture(t)
	size := boardtest.Size(t, 2, 1)
	before := boardtest.Layout(t, size, []board.Tile{boardtest.Tile(t, 0, 0, "land", "fire"), boardtest.Tile(t, 1, 0, "land", "water")}, nil)
	after := boardtest.Layout(t, size, []board.Tile{boardtest.Tile(t, 0, 0, "land", "fire"), boardtest.Tile(t, 1, 0, "land", "multi")}, nil)

	_, events := apply(t, f.withLayout(t, before), board.DecideBoardChangeLayout, f.changeLayoutCommand(after))

	require.Len(t, events, 1)
	event := events[0].(*board.BoardLayoutChangedEvent)
	require.Equal(t, []board.Tile{boardtest.Tile(t, 1, 0, "land", "multi")}, event.ChangedTiles)
	require.Empty(t, event.PlacedTiles)
	require.Empty(t, event.RemovedTiles)
}

// 大きさは変わらなくても持つ（変わったときだけ持つと、null を許す項目になるため）
func TestDecideBoardChangeLayout_CarriesTheSizeEvenWhenItIsTheSame(t *testing.T) {
	f := newFixture(t)
	layout := boardtest.Layout(t, boardtest.Size(t, 8, 8), []board.Tile{boardtest.Tile(t, 7, 7, "land", "fire")}, nil)

	_, events := apply(t, f.layoutBoundary(t), board.DecideBoardChangeLayout, f.changeLayoutCommand(layout))

	event := events[0].(*board.BoardLayoutChangedEvent)
	require.Equal(t, boardtest.Size(t, 8, 8), event.Size)
	require.Equal(t, []board.Tile{boardtest.Tile(t, 7, 7, "land", "fire")}, event.PlacedTiles)
}

// 大きさだけを変えたときも、マスの差分は空でイベントを作る。一覧は空でも nil にしない
func TestDecideBoardChangeLayout_EmitsTheSizeAloneWhenOnlyTheSizeChanges(t *testing.T) {
	f := newFixture(t)
	size := boardtest.Size(t, 5, 6)

	state, events := apply(t, f.layoutBoundary(t), board.DecideBoardChangeLayout, f.changeLayoutCommand(board.EmptyLayout(size)))

	require.Equal(t, []domain.Event{&board.BoardLayoutChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), BoardID: f.id, Size: size,
		PlacedTiles: []board.Tile{}, RemovedTiles: []board.Position{}, ChangedTiles: []board.Tile{},
		Connected: []board.Connection{}, Disconnected: []board.Connection{}, Paired: []board.Pair{}, Unpaired: []board.Pair{},
		ChangedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, size, layoutOf(t, state).Size())
}

// マスを消すと、そのマスのつながりも切れる（前と後の集合の差なので Disconnected に入る）
func TestDecideBoardChangeLayout_DisconnectsTheConnectionsOfARemovedTile(t *testing.T) {
	f := newFixture(t)
	after := boardtest.Layout(t, boardtest.Size(t, 3, 3), []board.Tile{boardtest.Tile(t, 0, 0, "base", ""), boardtest.Tile(t, 1, 0, "land", "fire")},
		[]board.Connection{boardtest.Connection(t, 0, 0, 1, 0)})

	_, events := apply(t, f.withLayout(t, lineLayout(t)), board.DecideBoardChangeLayout, f.changeLayoutCommand(after))

	event := events[0].(*board.BoardLayoutChangedEvent)
	require.Equal(t, []board.Position{boardtest.Position(t, 2, 0)}, event.RemovedTiles)
	require.Equal(t, []board.Connection{boardtest.Connection(t, 1, 0, 2, 0)}, event.Disconnected)
	require.Empty(t, event.Connected)
}

func TestDecideBoardChangeLayout_EmitsThePairDifferenceInOrder(t *testing.T) {
	f := newFixture(t)
	size := boardtest.Size(t, 4, 2)
	tiles := []board.Tile{
		boardtest.Tile(t, 0, 0, "warp", ""), boardtest.Tile(t, 3, 0, "warp", ""), boardtest.Tile(t, 0, 1, "warp", ""), boardtest.Tile(t, 3, 1, "warp", ""),
		boardtest.Tile(t, 1, 1, "bridge", ""), boardtest.Tile(t, 2, 1, "bridge", ""),
	}
	before := boardtest.Layout(t, size, tiles, nil, boardtest.Pair(t, 0, 0, 3, 0), boardtest.Pair(t, 1, 1, 2, 1))
	after := boardtest.Layout(t, size, tiles, nil, boardtest.Pair(t, 0, 0, 0, 1), boardtest.Pair(t, 3, 1, 3, 0), boardtest.Pair(t, 1, 1, 2, 1))

	state, events := apply(t, f.withLayout(t, before), board.DecideBoardChangeLayout, f.changeLayoutCommand(after))

	event := events[0].(*board.BoardLayoutChangedEvent)
	require.Equal(t, []board.Pair{boardtest.Pair(t, 0, 0, 0, 1), boardtest.Pair(t, 3, 0, 3, 1)}, event.Paired)
	require.Equal(t, []board.Pair{boardtest.Pair(t, 0, 0, 3, 0)}, event.Unpaired)
	require.Empty(t, event.PlacedTiles)
	require.Equal(t, after, layoutOf(t, state))
}

// マスを消すと、そのマスの対も切れる（前と後の集合の差なので Unpaired に入る）。種類を変えて対にできなくなった場合も同じ
func TestDecideBoardChangeLayout_UnpairsThePairsOfARemovedOrChangedTile(t *testing.T) {
	f := newFixture(t)
	size := boardtest.Size(t, 3, 1)
	tiles := []board.Tile{boardtest.Tile(t, 0, 0, "warp", ""), boardtest.Tile(t, 1, 0, "warp", ""), boardtest.Tile(t, 2, 0, "bridge", "")}
	withPairs := f.withLayout(t, boardtest.Layout(t, size, tiles, nil, boardtest.Pair(t, 0, 0, 1, 0)))
	removed := boardtest.Layout(t, size, tiles[:1], nil)
	changed := boardtest.Layout(t, size, []board.Tile{boardtest.Tile(t, 0, 0, "warp", ""), boardtest.Tile(t, 1, 0, "sanctuary", ""), tiles[2]}, nil)

	_, removedEvents := apply(t, withPairs, board.DecideBoardChangeLayout, f.changeLayoutCommand(removed))
	_, changedEvents := apply(t, withPairs, board.DecideBoardChangeLayout, f.changeLayoutCommand(changed))

	require.Equal(t, []board.Pair{boardtest.Pair(t, 0, 0, 1, 0)}, removedEvents[0].(*board.BoardLayoutChangedEvent).Unpaired)
	require.Equal(t, []board.Pair{boardtest.Pair(t, 0, 0, 1, 0)}, changedEvents[0].(*board.BoardLayoutChangedEvent).Unpaired)
}

// 保存済みのイベントが決まりを破る状態を作るなら、黙って受け入れず止める
func TestEvolveBoardLayout_RejectsAChangeThatBreaksTheLayoutRules(t *testing.T) {
	f := newFixture(t)
	withLine := f.withLayout(t, lineLayout(t))
	tests := map[string]*board.BoardLayoutChangedEvent{
		// (2,0) を消しても (1,0)-(2,0) のつながりが残る
		"removed_tile_keeps_connection": {RemovedTiles: []board.Position{boardtest.Position(t, 2, 0)}},
		// 拠点と土地は対にできない
		"pair_of_unpairable_tiles": {Paired: []board.Pair{boardtest.Pair(t, 0, 0, 1, 0)}},
	}
	for name, event := range tests {
		t.Run(name, func(t *testing.T) {
			event.BoardID, event.Size = f.id, boardtest.Size(t, 3, 3)

			_, err := board.EvolveBoardLayout(withLine, recordedEvents(withLine.GetVersions(), 3, event))

			require.ErrorIs(t, err, board.ErrInvalidLayout)
		})
	}
}

func TestEvolveBoardLayout_DoesNotChangeTheGivenState(t *testing.T) {
	f := newFixture(t)
	before := f.withLayout(t, lineLayout(t))

	apply(t, before, board.DecideBoardChangeLayout, f.changeLayoutCommand(board.EmptyLayout(boardtest.Size(t, 2, 2))))

	require.Equal(t, lineLayout(t), layoutOf(t, before))
}

// 公開はレイアウトを見ないので、拠点もチェックポイントも無いボードも公開できる（条件は使うとき・選ぶときに確かめる。2026-12-12 オーナー。core#226）
func TestDecideBoardPublish_PublishesWithoutCheckingTheLayout(t *testing.T) {
	f := newFixture(t)

	events, err := board.DecideBoardPublish(f.draftLifecycle(t), board.BoardPublishCommand{PublishedByOperatorID: f.operatorID}, changedAt)

	require.NoError(t, err)
	require.Equal(t, []domain.Event{&board.BoardPublishedEvent{EventMeta: domain.NewEventMeta(changedAt), BoardID: f.id, PublishedByOperatorID: f.operatorID}}, events)
	require.Equal(t, []domain.Tag{board.BoardLifecycleTag(f.id)}, events[0].Tags())
}

func TestDecideBoardStatus_MovesBetweenPublishedAndRetired(t *testing.T) {
	f := newFixture(t)
	published := f.publishedLifecycle(t)

	retired, retiredEvents := apply(t, published, board.DecideBoardRetire, board.BoardRetireCommand{RetiredByOperatorID: f.operatorID})
	republished, republishedEvents := apply(t, retired, board.DecideBoardPublish, board.BoardPublishCommand{PublishedByOperatorID: f.operatorID})

	require.Equal(t, board.StatusPublished, statusOf(t, published))
	require.Equal(t, []domain.Event{&board.BoardRetiredEvent{EventMeta: domain.NewEventMeta(changedAt), BoardID: f.id, RetiredByOperatorID: f.operatorID}}, retiredEvents)
	require.Equal(t, board.StatusRetired, statusOf(t, retired))
	require.Len(t, republishedEvents, 1)
	require.Equal(t, board.StatusPublished, statusOf(t, republished))
}

func TestDecideBoardRetire_RejectsDraft(t *testing.T) {
	f := newFixture(t)

	_, err := board.DecideBoardRetire(f.draftLifecycle(t), board.BoardRetireCommand{}, changedAt)

	require.ErrorIs(t, err, board.ErrInvalidStatusTransition)
}

// どの操作も自分の境界の状態だけを受け付ける（境界を取り違えた読み方・登録の前・削除の後を止める）
func TestDecideBoard_RejectsStatesOfOtherBoundaries(t *testing.T) {
	f := newFixture(t)
	layout, rules, lifecycle := f.layoutBoundary(t), f.defaultRulesBoundary(t), f.draftLifecycle(t)
	unregistered, deleted := board.BoardLayoutInitialState(f.id), f.deletedLayout(t)
	changeLayout := func(state board.BoardState) error {
		_, err := board.DecideBoardChangeLayout(state, f.changeLayoutCommand(board.EmptyLayout(boardtest.Size(t, 2, 2))), changedAt)
		return err
	}
	changeRules := func(state board.BoardState) error {
		_, err := board.DecideBoardChangeDefaultRules(state, board.BoardChangeDefaultRulesCommand{DefaultRules: boardtest.DefaultRules(t, 5000, 0, 200, 50, 12, 2, 8, 100, 40)}, changedAt)
		return err
	}
	publish := func(state board.BoardState) error {
		_, err := board.DecideBoardPublish(state, board.BoardPublishCommand{}, changedAt)
		return err
	}
	tests := map[string]error{
		"change_layout_on_rules":        changeLayout(rules),
		"change_layout_on_lifecycle":    changeLayout(lifecycle),
		"change_layout_on_unregistered": changeLayout(unregistered),
		"change_layout_on_deleted":      changeLayout(deleted),
		"change_rules_on_layout":        changeRules(layout),
		"publish_on_layout":             publish(layout),
		"publish_on_unregistered":       publish(board.BoardLifecycleInitialState(f.id)),
	}
	for name, err := range tests {
		t.Run(name, func(t *testing.T) {
			require.ErrorIs(t, err, board.ErrInvalidBoardState)
		})
	}
}

// 削除は、3 つの面のタグと、名簿の持ち主・今の名前のタグを書く。以後の操作はどの境界でも止まり、名前は手放される
func TestDecideBoardDelete_DeletesTheDraftAndReleasesItsName(t *testing.T) {
	f := newFixture(t)
	layout, rules, lifecycle := f.layoutBoundary(t), f.defaultRulesBoundary(t), f.draftLifecycle(t)
	named := registerName(t, f.id, "草原")

	events, err := board.DecideBoardDelete(layout, rules, lifecycle, ownerState(t, f.id, named...), board.BoardDeleteCommand{DeletedByOperatorID: f.operatorID}, changedAt)

	require.NoError(t, err)
	require.Equal(t, []domain.Event{&board.BoardDeletedEvent{
		EventMeta: domain.NewEventMeta(changedAt), BoardID: f.id, Name: boardtest.Name(t, "草原"), DeletedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{
		board.BoardLayoutSpecTag(f.id), board.BoardDefaultRulesSpecTag(f.id), board.BoardLifecycleTag(f.id),
		board.BoardNameTag(boardtest.Name(t, "草原")), board.BoardNameOwnerTag(f.id),
	}, events[0].Tags())
	layoutVersions := domain.Versions{board.BoardLayoutSpecTag(f.id): 2}
	rulesVersions := domain.Versions{board.BoardDefaultRulesSpecTag(f.id): 2}
	lifecycleVersions := domain.Versions{board.BoardLifecycleTag(f.id): 2}
	require.Equal(t, board.DeletedBoard{ID: f.id, Versions: layoutVersions, Position: 2}, saved(t, layout, events))
	require.Equal(t, board.DeletedBoard{ID: f.id, Versions: rulesVersions, Position: 2}, saved(t, rules, events))
	require.Equal(t, board.DeletedBoard{ID: f.id, Versions: lifecycleVersions, Position: 2}, saved(t, lifecycle, events))
	other := boardtest.ID(t, 31)
	_, reuseErr := board.DecideBoardNameRegister(nameState(t, other, "草原", append(named, events...)...), board.BoardNameRegisterCommand{BoardID: other, Name: boardtest.Name(t, "草原")}, changedAt)
	require.NoError(t, reuseErr)
	_, renameErr := board.DecideBoardNameChange(nameState(t, f.id, "砂漠", append(named, events...)...), board.BoardNameChangeCommand{BoardID: f.id, Name: boardtest.Name(t, "砂漠")}, changedAt)
	require.ErrorIs(t, renameErr, board.ErrBoardNotFound)
}

// 公開したものはスターターセット・部屋から使われうるため、準備中だけ消せる
func TestDecideBoardDelete_RejectsNotDraft(t *testing.T) {
	f := newFixture(t)
	named := registerName(t, f.id, "草原")
	tests := map[string]board.BoardState{
		"published": f.publishedLifecycle(t),
		"retired":   f.retiredLifecycle(t),
	}
	for name, lifecycle := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := board.DecideBoardDelete(f.layoutBoundary(t), f.defaultRulesBoundary(t), lifecycle, ownerState(t, f.id, named...), board.BoardDeleteCommand{}, changedAt)

			require.ErrorIs(t, err, board.ErrNotDraft)
		})
	}
}

// 1 回の Load にほかの面・リソースのイベントが並んでも、その境界のタグを持つイベントだけを当てる
func TestEvolveBoard_AppliesOnlyEventsWithTheTagOfTheBoundary(t *testing.T) {
	f := newFixture(t)
	history := f.registerEvents(t)
	_, layoutEvents := apply(t, f.layoutBoundary(t), board.DecideBoardChangeLayout, f.changeLayoutCommand(lineLayout(t)))
	rules := boardtest.DefaultRules(t, 5000, 0, 200, 50, 12, 2, 8, 100, 40)
	_, rulesEvents := apply(t, f.defaultRulesBoundary(t), board.DecideBoardChangeDefaultRules, board.BoardChangeDefaultRulesCommand{DefaultRules: rules})
	_, publishEvents := apply(t, f.draftLifecycle(t), board.DecideBoardPublish, board.BoardPublishCommand{})
	history = append(append(append(append(history, layoutEvents...), rulesEvents...), publishEvents...), registerName(t, f.id, "草原")...)
	recorded := recordedEvents(domain.Versions{}, 1, history...)

	layout, layoutErr := board.EvolveBoardLayout(board.BoardLayoutInitialState(f.id), recorded)
	defaultRules, rulesErr := board.EvolveBoardDefaultRules(board.BoardDefaultRulesInitialState(f.id), recorded)
	lifecycle, lifecycleErr := board.EvolveBoardLifecycle(board.BoardLifecycleInitialState(f.id), recorded)

	require.NoError(t, errors.Join(layoutErr, rulesErr, lifecycleErr))
	layoutVersions := domain.Versions{board.BoardLayoutSpecTag(f.id): 2}
	rulesVersions := domain.Versions{board.BoardDefaultRulesSpecTag(f.id): 2}
	lifecycleVersions := domain.Versions{board.BoardLifecycleTag(f.id): 2}
	require.Equal(t, board.BoardLayout{ID: f.id, PublicID: publicID, Layout: lineLayout(t), Versions: layoutVersions, Position: 2}, layout)
	require.Equal(t, board.BoardDefaultRules{ID: f.id, DefaultRules: rules, Versions: rulesVersions, Position: 3}, defaultRules)
	require.Equal(t, board.BoardLifecycle{ID: f.id, Status: board.StatusPublished, Versions: lifecycleVersions, Position: 4}, lifecycle)
}

func TestBoardNameTag_UsesTheNormalizedName(t *testing.T) {
	require.Equal(t, board.BoardNameTag(boardtest.Name(t, " fire 草原 ")), board.BoardNameTag(boardtest.Name(t, "Ｆire 草原")))
}

func TestDecideBoardNameRegister_RejectsANameInUse(t *testing.T) {
	f := newFixture(t)
	other := boardtest.ID(t, 31)
	state := nameState(t, other, "ＡＢＣ", registerName(t, f.id, "abc")...)

	_, err := board.DecideBoardNameRegister(state, board.BoardNameRegisterCommand{BoardID: other, Name: boardtest.Name(t, "ＡＢＣ")}, changedAt)

	require.ErrorIs(t, err, board.ErrNameAlreadyRegistered)
}

// 名前を変えると、前の名前は手放され、ほかのボードが使える
func TestDecideBoardNameChange_ReleasesThePreviousName(t *testing.T) {
	f := newFixture(t)
	registered := registerName(t, f.id, "草原")

	events, err := board.DecideBoardNameChange(nameState(t, f.id, "砂漠", registered...), board.BoardNameChangeCommand{BoardID: f.id, Name: boardtest.Name(t, "砂漠"), ChangedByOperatorID: f.operatorID}, changedAt)

	require.NoError(t, err)
	require.Equal(t, []domain.Event{&board.BoardNameChangedEvent{
		EventMeta: domain.NewEventMeta(changedAt), PreviousName: boardtest.Name(t, "草原"), Name: boardtest.Name(t, "砂漠"), BoardID: f.id, ChangedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{board.BoardNameTag(boardtest.Name(t, "草原")), board.BoardNameTag(boardtest.Name(t, "砂漠")), board.BoardNameOwnerTag(f.id)}, events[0].Tags())
	other := boardtest.ID(t, 31)
	_, reuseErr := board.DecideBoardNameRegister(nameState(t, other, "草原", append(registered, events...)...), board.BoardNameRegisterCommand{BoardID: other, Name: boardtest.Name(t, "草原")}, changedAt)
	require.NoError(t, reuseErr)
}

func TestDecideBoardNameChange_RejectsANameUsedByAnotherBoard(t *testing.T) {
	f := newFixture(t)
	history := append(registerName(t, f.id, "草原"), registerName(t, boardtest.ID(t, 31), "砂漠")...)

	_, err := board.DecideBoardNameChange(nameState(t, f.id, "砂漠", history...), board.BoardNameChangeCommand{BoardID: f.id, Name: boardtest.Name(t, "砂漠")}, changedAt)

	require.ErrorIs(t, err, board.ErrNameAlreadyRegistered)
}

func TestDecideBoardNameChange_IgnoresTheSameName(t *testing.T) {
	f := newFixture(t)

	events, err := board.DecideBoardNameChange(nameState(t, f.id, "草原", registerName(t, f.id, "草原")...), board.BoardNameChangeCommand{BoardID: f.id, Name: boardtest.Name(t, "草原")}, changedAt)

	require.NoError(t, err)
	require.Empty(t, events)
}

func TestDecideBoardNameChange_RejectsABoardNotInTheRoster(t *testing.T) {
	f := newFixture(t)
	other := boardtest.ID(t, 31)

	_, err := board.DecideBoardNameChange(nameState(t, other, "砂漠", registerName(t, f.id, "草原")...), board.BoardNameChangeCommand{BoardID: other, Name: boardtest.Name(t, "砂漠")}, changedAt)

	require.ErrorIs(t, err, board.ErrBoardNotFound)
}

// 名前のタグを読まなくても、今の名前のタグの版は、その名前を得たイベントから取る（削除で今の名前のタグを書くため）
func TestEvolveBoardNameOwner_TakesTheVersionOfItsCurrentName(t *testing.T) {
	f := newFixture(t)
	other := boardtest.ID(t, 31)
	history := append(registerName(t, other, "草原"), registerName(t, f.id, "砂漠")...)
	history = append(history, renameName(t, other, "荒野", history...)...)
	history = append(history, renameName(t, f.id, "草原", history...)...)

	state := ownerState(t, f.id, history...)

	require.Equal(t, boardtest.Name(t, "草原"), state.Current)
	require.Equal(t, int64(4), state.Position)
	require.Equal(t, domain.Versions{
		board.BoardNameOwnerTag(f.id):               2,
		board.BoardNameTag(boardtest.Name(t, "草原")): 3,
	}, state.Versions)
}

// 保存した payload から同じイベントに戻る（名前は Go の項目名。項目名を変えると保存済みのイベントが読めなくなる）
func TestBoardEvents_PayloadRoundTrips(t *testing.T) {
	f := newFixture(t)
	events := f.registerEvents(t)
	layout := boardtest.Layout(t, boardtest.Size(t, 4, 3),
		[]board.Tile{boardtest.Tile(t, 0, 0, "warp", ""), boardtest.Tile(t, 3, 0, "warp", ""), boardtest.Tile(t, 1, 0, "land", "fire"), boardtest.Tile(t, 0, 1, "base", "")},
		[]board.Connection{boardtest.Connection(t, 0, 1, 0, 0)}, boardtest.Pair(t, 0, 0, 3, 0))
	_, layoutEvents := apply(t, f.layoutBoundary(t), board.DecideBoardChangeLayout, f.changeLayoutCommand(layout))
	_, rulesEvents := apply(t, f.defaultRulesBoundary(t), board.DecideBoardChangeDefaultRules, board.BoardChangeDefaultRulesCommand{
		DefaultRules: boardtest.DefaultRules(t, 5000, 0, 200, 50, 12, 2, 8, 100, 40), ChangedByOperatorID: f.operatorID,
	})
	published, publishEvents := apply(t, f.draftLifecycle(t), board.DecideBoardPublish, board.BoardPublishCommand{PublishedByOperatorID: f.operatorID})
	_, retireEvents := apply(t, published, board.DecideBoardRetire, board.BoardRetireCommand{RetiredByOperatorID: f.operatorID})
	named := registerName(t, f.id, "草原")
	renamed := renameName(t, f.id, "砂漠", named...)
	deleted, err := board.DecideBoardDelete(f.layoutBoundary(t), f.defaultRulesBoundary(t), f.draftLifecycle(t), ownerState(t, f.id, append(named, renamed...)...), board.BoardDeleteCommand{DeletedByOperatorID: f.operatorID}, changedAt)
	require.NoError(t, err)
	for _, more := range [][]domain.Event{layoutEvents, rulesEvents, publishEvents, retireEvents, named, renamed, deleted} {
		events = append(events, more...)
	}
	decoders := map[domain.EventName]domain.EventDecoder{}
	for _, def := range board.Types().EventTypes {
		decoders[def.Name] = def.Decode
	}

	require.Len(t, events, len(decoders))
	for _, event := range events {
		t.Run(event.EventType().String(), func(t *testing.T) {
			payload, err := domain.MarshalPayload(event)
			require.NoError(t, err)

			restored, err := decoders[event.EventType()](event.GetMeta(), event.SchemaVersion(), payload)

			require.NoError(t, err)
			require.Equal(t, event, restored)
		})
	}
}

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

func TestStatus_Transitions(t *testing.T) {
	tests := map[string]struct {
		from        board.Status
		retire      bool
		want        board.Status
		wantChanged bool
		wantErr     error
	}{
		"publish_draft":     {from: board.StatusDraft, want: board.StatusPublished, wantChanged: true},
		"publish_retired":   {from: board.StatusRetired, want: board.StatusPublished, wantChanged: true},
		"publish_published": {from: board.StatusPublished, want: board.StatusPublished},
		"retire_published":  {from: board.StatusPublished, retire: true, want: board.StatusRetired, wantChanged: true},
		"retire_retired":    {from: board.StatusRetired, retire: true, want: board.StatusRetired},
		"retire_draft":      {from: board.StatusDraft, retire: true, want: board.StatusDraft, wantErr: board.ErrInvalidStatusTransition},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			move := tt.from.Publish
			if tt.retire {
				move = tt.from.Retire
			}

			status, changed, err := move()

			require.ErrorIs(t, err, tt.wantErr)
			require.Equal(t, tt.want, status)
			require.Equal(t, tt.wantChanged, changed)
		})
	}
}

func TestNewStatus_RejectsAnUnknownValue(t *testing.T) {
	_, err := board.NewStatus("archived")

	require.ErrorIs(t, err, board.ErrStatusUnknown)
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
