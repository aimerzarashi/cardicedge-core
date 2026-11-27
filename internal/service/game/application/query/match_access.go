package query

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/match"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/player"
)

// 対戦を開き、対戦の内部の ID を返す。無い対戦は ErrMatchNotFound
type AuthorizeMatchFunc func(ctx context.Context, playerID uuid.UUID, matchID uuid.UUID) (match.ID, error)

// 対戦を開き、対戦の内部の ID・今の状態・見ているプレイヤーの内部の ID を返す（MatchAccess.Open）
type OpenMatchFunc func(ctx context.Context, playerID uuid.UUID, matchID uuid.UUID) (match.ID, match.Match, player.ID, error)

// 対戦の公開 ID から、見ているプレイヤーが読める対戦を開く（状態・進み・差分の読み出しで同じ判定にするため 1 か所にまとめる）。
// 登録済みのプレイヤーなら、参加していない対戦も読める（対戦のデバッグの画面を参加者以外も開けるようにするため。core は
// どの画面から呼ばれたかを知らないので、画面を出すかは game の設定で切り替える。2026-11-27 オーナー。core#214。前は参加者と、
// その対戦を始めた部屋を作った人だけだった。core#179）。参加していない人は見ている人として扱い、伏せたものは見せない
type MatchAccess struct {
	eventStore domain.EventStore[match.ID, match.Event, match.State]
	matches    domain.Identifier[match.ID]
	players    domain.Identifier[player.ID]
}

func NewMatchAccess(
	eventStore domain.EventStore[match.ID, match.Event, match.State],
	matches domain.Identifier[match.ID],
	players domain.Identifier[player.ID],
) *MatchAccess {
	return &MatchAccess{eventStore: eventStore, matches: matches, players: players}
}

// 見ているプレイヤーの内部の ID も返す（参加者の何番目かを割り出して、その人に見せるものを決めるため）
func (a *MatchAccess) Open(ctx context.Context, playerID uuid.UUID, matchID uuid.UUID) (match.ID, match.Match, player.ID, error) {
	id, err := a.matches.Resolve(ctx, matchID)
	if errors.Is(err, domain.ErrEntityNotFound) {
		return 0, match.Match{}, 0, ErrMatchNotFound
	}
	if err != nil {
		return 0, match.Match{}, 0, err
	}
	viewer, err := a.players.Resolve(ctx, playerID)
	if err != nil {
		return 0, match.Match{}, 0, err
	}
	state, err := a.eventStore.Load(ctx, id)
	if err != nil {
		return 0, match.Match{}, 0, err
	}
	current, ok := state.(match.Match)
	if !ok {
		return 0, match.Match{}, 0, ErrMatchNotFound
	}
	return id, current, viewer, nil
}

// AuthorizeMatchFunc として渡す
func (a *MatchAccess) Authorize(ctx context.Context, playerID uuid.UUID, matchID uuid.UUID) (match.ID, error) {
	id, _, _, err := a.Open(ctx, playerID, matchID)
	return id, err
}
