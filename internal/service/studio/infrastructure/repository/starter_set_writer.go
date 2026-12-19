package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/aarondl/sqlboiler/v4/boil"
	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/starterset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/orm/sqlboiler/models"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
)

// 登録より前に、そのスターターセットのほかのイベントを当てようとした（ErrCardNotProjected と同じく、ふだんは起きない）
var ErrStarterSetNotProjected = errors.New("repository: starter set is not projected before its later events")

// イベントはスターターセット・3 つの割り当て・操作したオペレーターを内部 ID で持ち、行は公開 ID で持つため、それぞれの引き方を持つ
type StarterSetWriter struct {
	starterSets domain.Identifier[starterset.ID]
	presetDecks domain.Identifier[presetdeck.ID]
	boards      domain.Identifier[board.ID]
	npcAvatars  domain.Identifier[npcavatar.ID]
	operators   domain.Identifier[operator.ID]
}

func NewStarterSetWriter(
	starterSets domain.Identifier[starterset.ID],
	presetDecks domain.Identifier[presetdeck.ID],
	boards domain.Identifier[board.ID],
	npcAvatars domain.Identifier[npcavatar.ID],
	operators domain.Identifier[operator.ID],
) *StarterSetWriter {
	return &StarterSetWriter{starterSets: starterSets, presetDecks: presetDecks, boards: boards, npcAvatars: npcAvatars, operators: operators}
}

// 行が無ければ ErrStarterSetNotProjected
func (w *StarterSetWriter) Get(ctx context.Context, starterSetID starterset.ID) (readmodel.StarterSet, error) {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return readmodel.StarterSet{}, err
	}
	publicID, err := w.starterSets.PublicID(ctx, starterSetID)
	if err != nil {
		return readmodel.StarterSet{}, err
	}
	row, err := models.FindStarterSet(ctx, exec, publicID.String())
	if errors.Is(err, sql.ErrNoRows) {
		return readmodel.StarterSet{}, fmt.Errorf("%w: %s", ErrStarterSetNotProjected, publicID)
	}
	if err != nil {
		return readmodel.StarterSet{}, err
	}
	state, err := starterSetFromRow(row)
	if err != nil {
		return readmodel.StarterSet{}, err
	}
	presetDeckIDs, err := internalIDsInOrder(ctx, w.presetDecks, state.Metadata.UnlockPresetDecks)
	if err != nil {
		return readmodel.StarterSet{}, fmt.Errorf("starter_sets.metadata.unlock_preset_decks of %s: %w", publicID, err)
	}
	boardIDs, err := internalIDsInOrder(ctx, w.boards, state.Metadata.UnlockBoards)
	if err != nil {
		return readmodel.StarterSet{}, fmt.Errorf("starter_sets.metadata.unlock_boards of %s: %w", publicID, err)
	}
	npcAvatarIDs, err := internalIDsInOrder(ctx, w.npcAvatars, state.Metadata.UnlockNPCAvatars)
	if err != nil {
		return readmodel.StarterSet{}, fmt.Errorf("starter_sets.metadata.unlock_npc_avatars of %s: %w", publicID, err)
	}
	registeredBy, err := w.operators.Resolve(ctx, state.Metadata.RegisteredBy)
	if err != nil {
		return readmodel.StarterSet{}, err
	}
	updatedBy, err := w.operators.Resolve(ctx, state.Metadata.UpdatedBy)
	if err != nil {
		return readmodel.StarterSet{}, err
	}
	state.PresetDeckIDs, state.BoardIDs, state.NPCAvatarIDs = presetDeckIDs, boardIDs, npcAvatarIDs
	state.RegisteredBy, state.UpdatedBy = registeredBy, updatedBy
	// metadata の割り当てと人は書くときに入れる値なので、Evolve が作る状態と同じく空にして返す（古い公開 ID を持ち回らないため）
	state.Metadata.UnlockPresetDecks, state.Metadata.UnlockBoards, state.Metadata.UnlockNPCAvatars = nil, nil, nil
	state.Metadata.RegisteredBy, state.Metadata.UpdatedBy = uuid.Nil, uuid.Nil
	return state, nil
}

// すべての列をイベントから作った値で書く。3 つの割り当ては割り当てた順のまま公開 ID にする
func (w *StarterSetWriter) Upsert(ctx context.Context, state readmodel.StarterSet) error {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return err
	}
	unlockPresetDecks, err := publicIDsInOrder(ctx, w.presetDecks, state.PresetDeckIDs)
	if err != nil {
		return fmt.Errorf("grant decks of starter set %s: %w", state.StarterSetID, err)
	}
	unlockBoards, err := publicIDsInOrder(ctx, w.boards, state.BoardIDs)
	if err != nil {
		return fmt.Errorf("unlock boards of starter set %s: %w", state.StarterSetID, err)
	}
	unlockNPCAvatars, err := publicIDsInOrder(ctx, w.npcAvatars, state.NPCAvatarIDs)
	if err != nil {
		return fmt.Errorf("unlock npc avatars of starter set %s: %w", state.StarterSetID, err)
	}
	registeredBy, err := w.operators.PublicID(ctx, state.RegisteredBy)
	if err != nil {
		return err
	}
	updatedBy, err := w.operators.PublicID(ctx, state.UpdatedBy)
	if err != nil {
		return err
	}
	metadata := state.Metadata
	metadata.UnlockPresetDecks, metadata.UnlockBoards, metadata.UnlockNPCAvatars = unlockPresetDecks, unlockBoards, unlockNPCAvatars
	metadata.RegisteredBy, metadata.UpdatedBy = registeredBy, updatedBy
	raw, err := json.Marshal(metadata)
	if err != nil {
		return err
	}
	row := &models.StarterSet{StarterSetID: state.StarterSetID.String(), SortName: state.SortName, Availability: string(state.Availability), Publication: string(state.Publication), Metadata: raw}
	return row.Upsert(ctx, exec, true,
		[]string{models.StarterSetColumns.StarterSetID},
		boil.Whitelist(models.StarterSetColumns.SortName, models.StarterSetColumns.Availability, models.StarterSetColumns.Publication, models.StarterSetColumns.Metadata),
		boil.Infer(),
	)
}

// 行が無くてもエラーにしない（削除のイベントをもう一度当てても同じ結果になるように）
func (w *StarterSetWriter) Delete(ctx context.Context, state readmodel.StarterSet) error {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return err
	}
	if _, err := models.StarterSets(models.StarterSetWhere.StarterSetID.EQ(state.StarterSetID.String())).DeleteAll(ctx, exec); err != nil {
		return err
	}
	return nil
}

// 人・割り当ては公開 ID のまま metadata に入っている（内部 ID への引き直しは Get がする）
func starterSetFromRow(row *models.StarterSet) (readmodel.StarterSet, error) {
	starterSetID, err := uuid.Parse(row.StarterSetID)
	if err != nil {
		return readmodel.StarterSet{}, err
	}
	availability, err := readmodel.NewAvailability(row.Availability)
	if err != nil {
		return readmodel.StarterSet{}, err
	}
	publication, err := readmodel.NewPublication(row.Publication)
	if err != nil {
		return readmodel.StarterSet{}, err
	}
	var metadata readmodel.StarterSetMetadata
	if err := json.Unmarshal(row.Metadata, &metadata); err != nil {
		return readmodel.StarterSet{}, fmt.Errorf("starter_sets.metadata of %s: %w", row.StarterSetID, err)
	}
	return readmodel.StarterSet{StarterSetID: starterSetID, SortName: row.SortName, Availability: availability, Publication: publication, Metadata: metadata}, nil
}
