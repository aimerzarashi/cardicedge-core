package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
)

// 登録より前に、そのデッキのほかのイベントを当てようとした（ErrCardNotProjected と同じく、ふだんは起きない）
var ErrDeckNotProjected = errors.New("repository: deck is not projected before its later events")

// preset_decks・npc_decks を書く。イベントはデッキ・カード・オペレーターを内部 ID で持ち、行は公開 ID で持つため、3 つの引き方を持つ
type DeckWriter[I domain.ID] struct {
	table     deckTable
	decks     domain.Identifier[I]
	cards     domain.Identifier[card.ID]
	operators domain.Identifier[operator.ID]
}

func NewPresetDeckWriter(
	decks domain.Identifier[presetdeck.ID], cards domain.Identifier[card.ID], operators domain.Identifier[operator.ID],
) *DeckWriter[presetdeck.ID] {
	return &DeckWriter[presetdeck.ID]{table: presetDeckTable, decks: decks, cards: cards, operators: operators}
}

func NewNPCDeckWriter(
	decks domain.Identifier[npcdeck.ID], cards domain.Identifier[card.ID], operators domain.Identifier[operator.ID],
) *DeckWriter[npcdeck.ID] {
	return &DeckWriter[npcdeck.ID]{table: npcDeckTable, decks: decks, cards: cards, operators: operators}
}

// 行が無ければ ErrDeckNotProjected
func (w *DeckWriter[I]) Get(ctx context.Context, deckID I) (readmodel.Deck, error) {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return readmodel.Deck{}, err
	}
	publicID, err := w.decks.PublicID(ctx, deckID)
	if err != nil {
		return readmodel.Deck{}, err
	}
	row, err := w.table.find(ctx, exec, publicID.String())
	if errors.Is(err, sql.ErrNoRows) {
		return readmodel.Deck{}, fmt.Errorf("%w: %s %s", ErrDeckNotProjected, w.table.name, publicID)
	}
	if err != nil {
		return readmodel.Deck{}, err
	}
	state, err := w.deckFromRow(row)
	if err != nil {
		return readmodel.Deck{}, err
	}
	cardPublicIDs := make([]uuid.UUID, len(state.Metadata.Cards))
	for i, entry := range state.Metadata.Cards {
		cardPublicIDs[i] = entry.CardID
	}
	cardIDs, err := w.cards.ResolveAll(ctx, cardPublicIDs)
	if err != nil {
		return readmodel.Deck{}, err
	}
	state.Cards = make(map[card.ID]int, len(state.Metadata.Cards))
	for _, entry := range state.Metadata.Cards {
		cardID, ok := cardIDs[entry.CardID]
		if !ok {
			return readmodel.Deck{}, fmt.Errorf("repository: card %s in %s %s has no internal id", entry.CardID, w.table.name, publicID)
		}
		state.Cards[cardID] = entry.Count
	}
	registeredBy, err := w.operators.Resolve(ctx, state.Metadata.RegisteredBy)
	if err != nil {
		return readmodel.Deck{}, err
	}
	updatedBy, err := w.operators.Resolve(ctx, state.Metadata.UpdatedBy)
	if err != nil {
		return readmodel.Deck{}, err
	}
	state.RegisteredBy, state.UpdatedBy = registeredBy, updatedBy
	// metadata のカードと人は書くときに入れる値なので、Evolve が作る状態と同じく空にして返す（古い公開 ID を持ち回らないため）
	state.Metadata.Cards = nil
	state.Metadata.RegisteredBy, state.Metadata.UpdatedBy = uuid.Nil, uuid.Nil
	return state, nil
}

// すべての列をイベントから作った値で書く。カードは公開 ID の順に並べる（同じ状態から同じ行を作るため）
func (w *DeckWriter[I]) Upsert(ctx context.Context, state readmodel.Deck) error {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return err
	}
	cardIDs := slices.Collect(maps.Keys(state.Cards))
	cardPublicIDs, err := w.cards.PublicIDs(ctx, cardIDs)
	if err != nil {
		return err
	}
	cards := make([]readmodel.DeckCard, 0, len(state.Cards))
	for cardID, count := range state.Cards {
		publicID, ok := cardPublicIDs[cardID]
		if !ok {
			return fmt.Errorf("repository: card %d in %s %s has no public id", cardID.Int64(), w.table.name, state.DeckID)
		}
		cards = append(cards, readmodel.DeckCard{CardID: publicID, Count: count})
	}
	slices.SortFunc(cards, func(a, b readmodel.DeckCard) int {
		return strings.Compare(a.CardID.String(), b.CardID.String())
	})
	registeredBy, err := w.operators.PublicID(ctx, state.RegisteredBy)
	if err != nil {
		return err
	}
	updatedBy, err := w.operators.PublicID(ctx, state.UpdatedBy)
	if err != nil {
		return err
	}
	metadata := state.Metadata
	metadata.Cards = cards
	metadata.RegisteredBy, metadata.UpdatedBy = registeredBy, updatedBy
	raw, err := json.Marshal(metadata)
	if err != nil {
		return err
	}
	return w.table.upsert(ctx, exec, deckRow{
		DeckID: state.DeckID.String(), SortName: state.SortName, Availability: string(state.Availability), Publication: string(state.Publication), TotalCount: state.TotalCount(), Metadata: raw,
	})
}

// 行が無くてもエラーにしない（削除のイベントをもう一度当てても同じ結果になるように）
func (w *DeckWriter[I]) Delete(ctx context.Context, state readmodel.Deck) error {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return err
	}
	return w.table.delete(ctx, exec, state.DeckID.String())
}

// カードと人は公開 ID のまま metadata に入っている（内部 ID への引き直しは Get がする）
func (w *DeckWriter[I]) deckFromRow(row deckRow) (readmodel.Deck, error) {
	deckID, err := uuid.Parse(row.DeckID)
	if err != nil {
		return readmodel.Deck{}, err
	}
	availability, err := readmodel.NewAvailability(row.Availability)
	if err != nil {
		return readmodel.Deck{}, err
	}
	publication, err := readmodel.NewPublication(row.Publication)
	if err != nil {
		return readmodel.Deck{}, err
	}
	var metadata readmodel.DeckMetadata
	if err := json.Unmarshal(row.Metadata, &metadata); err != nil {
		return readmodel.Deck{}, fmt.Errorf("%s.metadata of %s: %w", w.table.name, row.DeckID, err)
	}
	return readmodel.Deck{DeckID: deckID, SortName: row.SortName, Availability: availability, Publication: publication, Metadata: metadata}, nil
}
