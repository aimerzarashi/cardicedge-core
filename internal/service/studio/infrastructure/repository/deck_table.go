package repository

import (
	"context"

	"github.com/aarondl/sqlboiler/v4/boil"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/orm/sqlboiler/models"
)

// preset_decks・npc_decks の 1 行。2 つの表は列が同じなので、書き方と読み方をこの形で共有し、表ごとの違い（表の名前・鍵の列・
// sqlboiler の型）だけを deckTable に持たせる
type deckRow struct {
	DeckID       string
	SortName     string
	Availability string
	Publication  string
	TotalCount   int
	Metadata     []byte
}

type deckTable struct {
	// List の SQL に入れる表と鍵の列の名前（値ではないので引数にできない）
	name     string
	idColumn string
	// 行が無ければ sql.ErrNoRows
	find   func(ctx context.Context, exec boil.ContextExecutor, deckID string) (deckRow, error)
	upsert func(ctx context.Context, exec boil.ContextExecutor, row deckRow) error
	delete func(ctx context.Context, exec boil.ContextExecutor, deckID string) error
}

var presetDeckTable = deckTable{
	name:     models.TableNames.PresetDecks,
	idColumn: models.PresetDeckColumns.PresetDeckID,
	find: func(ctx context.Context, exec boil.ContextExecutor, deckID string) (deckRow, error) {
		row, err := models.FindPresetDeck(ctx, exec, deckID)
		if err != nil {
			return deckRow{}, err
		}
		return deckRow{DeckID: row.PresetDeckID, SortName: row.SortName, Availability: row.Availability, Publication: row.Publication, TotalCount: row.TotalCount, Metadata: row.Metadata}, nil
	},
	upsert: func(ctx context.Context, exec boil.ContextExecutor, row deckRow) error {
		model := &models.PresetDeck{PresetDeckID: row.DeckID, SortName: row.SortName, Availability: row.Availability, Publication: row.Publication, TotalCount: row.TotalCount, Metadata: row.Metadata}
		return model.Upsert(ctx, exec, true,
			[]string{models.PresetDeckColumns.PresetDeckID},
			boil.Whitelist(models.PresetDeckColumns.SortName, models.PresetDeckColumns.Availability, models.PresetDeckColumns.Publication, models.PresetDeckColumns.TotalCount, models.PresetDeckColumns.Metadata),
			boil.Infer(),
		)
	},
	delete: func(ctx context.Context, exec boil.ContextExecutor, deckID string) error {
		_, err := models.PresetDecks(models.PresetDeckWhere.PresetDeckID.EQ(deckID)).DeleteAll(ctx, exec)
		return err
	},
}

var npcDeckTable = deckTable{
	name:     models.TableNames.NPCDecks,
	idColumn: models.NPCDeckColumns.NPCDeckID,
	find: func(ctx context.Context, exec boil.ContextExecutor, deckID string) (deckRow, error) {
		row, err := models.FindNPCDeck(ctx, exec, deckID)
		if err != nil {
			return deckRow{}, err
		}
		return deckRow{DeckID: row.NPCDeckID, SortName: row.SortName, Availability: row.Availability, Publication: row.Publication, TotalCount: row.TotalCount, Metadata: row.Metadata}, nil
	},
	upsert: func(ctx context.Context, exec boil.ContextExecutor, row deckRow) error {
		model := &models.NPCDeck{NPCDeckID: row.DeckID, SortName: row.SortName, Availability: row.Availability, Publication: row.Publication, TotalCount: row.TotalCount, Metadata: row.Metadata}
		return model.Upsert(ctx, exec, true,
			[]string{models.NPCDeckColumns.NPCDeckID},
			boil.Whitelist(models.NPCDeckColumns.SortName, models.NPCDeckColumns.Availability, models.NPCDeckColumns.Publication, models.NPCDeckColumns.TotalCount, models.NPCDeckColumns.Metadata),
			boil.Infer(),
		)
	},
	delete: func(ctx context.Context, exec boil.ContextExecutor, deckID string) error {
		_, err := models.NPCDecks(models.NPCDeckWhere.NPCDeckID.EQ(deckID)).DeleteAll(ctx, exec)
		return err
	},
}
