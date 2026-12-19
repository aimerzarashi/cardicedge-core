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
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/orm/sqlboiler/models"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
)

// 登録より前に、その NPC のアバターのほかのイベントを当てようとした（ErrCardNotProjected と同じく、ふだんは起きない）
var ErrNPCAvatarNotProjected = errors.New("repository: npc avatar is not projected before its later events")

// イベントは NPC のアバター・使うデッキと思考パターン・操作したオペレーターを内部 ID で持ち、行は公開 ID で持つため、それぞれの引き方を持つ
type NPCAvatarWriter struct {
	npcAvatars  domain.Identifier[npcavatar.ID]
	npcDecks    domain.Identifier[npcdeck.ID]
	npcMindsets domain.Identifier[npcmindset.ID]
	operators   domain.Identifier[operator.ID]
}

func NewNPCAvatarWriter(
	npcAvatars domain.Identifier[npcavatar.ID],
	npcDecks domain.Identifier[npcdeck.ID],
	npcMindsets domain.Identifier[npcmindset.ID],
	operators domain.Identifier[operator.ID],
) *NPCAvatarWriter {
	return &NPCAvatarWriter{npcAvatars: npcAvatars, npcDecks: npcDecks, npcMindsets: npcMindsets, operators: operators}
}

// 行が無ければ ErrNPCAvatarNotProjected
func (w *NPCAvatarWriter) Get(ctx context.Context, npcAvatarID npcavatar.ID) (readmodel.NPCAvatar, error) {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return readmodel.NPCAvatar{}, err
	}
	publicID, err := w.npcAvatars.PublicID(ctx, npcAvatarID)
	if err != nil {
		return readmodel.NPCAvatar{}, err
	}
	row, err := models.FindNPCAvatar(ctx, exec, publicID.String())
	if errors.Is(err, sql.ErrNoRows) {
		return readmodel.NPCAvatar{}, fmt.Errorf("%w: %s", ErrNPCAvatarNotProjected, publicID)
	}
	if err != nil {
		return readmodel.NPCAvatar{}, err
	}
	state, err := npcAvatarFromRow(row)
	if err != nil {
		return readmodel.NPCAvatar{}, err
	}
	npcDeckIDs, err := internalIDsInOrder(ctx, w.npcDecks, state.Metadata.Decks)
	if err != nil {
		return readmodel.NPCAvatar{}, fmt.Errorf("npc_avatars.metadata.decks of %s: %w", publicID, err)
	}
	npcMindsetIDs, err := internalIDsInOrder(ctx, w.npcMindsets, state.Metadata.Mindsets)
	if err != nil {
		return readmodel.NPCAvatar{}, fmt.Errorf("npc_avatars.metadata.mindsets of %s: %w", publicID, err)
	}
	registeredBy, err := w.operators.Resolve(ctx, state.Metadata.RegisteredBy)
	if err != nil {
		return readmodel.NPCAvatar{}, err
	}
	updatedBy, err := w.operators.Resolve(ctx, state.Metadata.UpdatedBy)
	if err != nil {
		return readmodel.NPCAvatar{}, err
	}
	state.NPCDeckIDs, state.NPCMindsetIDs = npcDeckIDs, npcMindsetIDs
	state.RegisteredBy, state.UpdatedBy = registeredBy, updatedBy
	// metadata の割り当てと人は書くときに入れる値なので、Evolve が作る状態と同じく空にして返す（古い公開 ID を持ち回らないため）
	state.Metadata.Decks, state.Metadata.Mindsets = nil, nil
	state.Metadata.RegisteredBy, state.Metadata.UpdatedBy = uuid.Nil, uuid.Nil
	return state, nil
}

// すべての列をイベントから作った値で書く。使うデッキ・思考パターンは割り当てた順のまま公開 ID にする
func (w *NPCAvatarWriter) Upsert(ctx context.Context, state readmodel.NPCAvatar) error {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return err
	}
	decks, err := publicIDsInOrder(ctx, w.npcDecks, state.NPCDeckIDs)
	if err != nil {
		return fmt.Errorf("decks of npc avatar %s: %w", state.NPCAvatarID, err)
	}
	mindsets, err := publicIDsInOrder(ctx, w.npcMindsets, state.NPCMindsetIDs)
	if err != nil {
		return fmt.Errorf("mindsets of npc avatar %s: %w", state.NPCAvatarID, err)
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
	metadata.Decks, metadata.Mindsets = decks, mindsets
	metadata.RegisteredBy, metadata.UpdatedBy = registeredBy, updatedBy
	raw, err := json.Marshal(metadata)
	if err != nil {
		return err
	}
	row := &models.NPCAvatar{NPCAvatarID: state.NPCAvatarID.String(), SortName: state.SortName, Availability: string(state.Availability), Publication: string(state.Publication), Metadata: raw}
	return row.Upsert(ctx, exec, true,
		[]string{models.NPCAvatarColumns.NPCAvatarID},
		boil.Whitelist(models.NPCAvatarColumns.SortName, models.NPCAvatarColumns.Availability, models.NPCAvatarColumns.Publication, models.NPCAvatarColumns.Metadata),
		boil.Infer(),
	)
}

// 行が無くてもエラーにしない（削除のイベントをもう一度当てても同じ結果になるように）
func (w *NPCAvatarWriter) Delete(ctx context.Context, state readmodel.NPCAvatar) error {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return err
	}
	if _, err := models.NPCAvatars(models.NPCAvatarWhere.NPCAvatarID.EQ(state.NPCAvatarID.String())).DeleteAll(ctx, exec); err != nil {
		return err
	}
	return nil
}

// 人・割り当ては公開 ID のまま metadata に入っている（内部 ID への引き直しは Get がする）
func npcAvatarFromRow(row *models.NPCAvatar) (readmodel.NPCAvatar, error) {
	npcAvatarID, err := uuid.Parse(row.NPCAvatarID)
	if err != nil {
		return readmodel.NPCAvatar{}, err
	}
	availability, err := readmodel.NewAvailability(row.Availability)
	if err != nil {
		return readmodel.NPCAvatar{}, err
	}
	publication, err := readmodel.NewPublication(row.Publication)
	if err != nil {
		return readmodel.NPCAvatar{}, err
	}
	var metadata readmodel.NPCAvatarMetadata
	if err := json.Unmarshal(row.Metadata, &metadata); err != nil {
		return readmodel.NPCAvatar{}, fmt.Errorf("npc_avatars.metadata of %s: %w", row.NPCAvatarID, err)
	}
	return readmodel.NPCAvatar{NPCAvatarID: npcAvatarID, SortName: row.SortName, Availability: availability, Publication: publication, Metadata: metadata}, nil
}

// 並びを保ったまま内部 ID にする。引けない公開 ID は誤り（削除しても識別子は残るので、ふだんは起きない）
func internalIDsInOrder[I domain.ID](ctx context.Context, identifier domain.Identifier[I], publicIDs []uuid.UUID) ([]I, error) {
	resolved, err := identifier.ResolveAll(ctx, publicIDs)
	if err != nil {
		return nil, err
	}
	ids := make([]I, len(publicIDs))
	for i, publicID := range publicIDs {
		id, ok := resolved[publicID]
		if !ok {
			return nil, fmt.Errorf("repository: %s has no internal id", publicID)
		}
		ids[i] = id
	}
	return ids, nil
}

// 並びを保ったまま公開 ID にする。空でも [] で書く（読む側が null と空を分けずに済むように）
func publicIDsInOrder[I domain.ID](ctx context.Context, identifier domain.Identifier[I], ids []I) ([]uuid.UUID, error) {
	resolved, err := identifier.PublicIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	publicIDs := make([]uuid.UUID, len(ids))
	for i, id := range ids {
		publicID, ok := resolved[id]
		if !ok {
			return nil, fmt.Errorf("repository: %d has no public id", id.Int64())
		}
		publicIDs[i] = publicID
	}
	return publicIDs, nil
}
