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
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/orm/sqlboiler/models"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
)

// 登録より前に、そのカードのほかのイベントを当てようとした。登録は同じ取引で先に保存し、同じ単位で id の順に当てるので、
// ふだんは起きない。起きたら、保存の順か単位の鍵の誤り（黙って行を作ると、登録の日時と公開 ID の無い行ができる）
var ErrCardNotProjected = errors.New("repository: card is not projected before its later events")

// イベントはカードと操作したオペレーターを内部 ID で持ち、行は公開 ID で持つため、両方の引き方を持つ
type CardWriter struct {
	cards     domain.Identifier[card.ID]
	operators domain.Identifier[operator.ID]
}

func NewCardWriter(cards domain.Identifier[card.ID], operators domain.Identifier[operator.ID]) *CardWriter {
	return &CardWriter{cards: cards, operators: operators}
}

// 行が無ければ ErrCardNotProjected
func (w *CardWriter) Get(ctx context.Context, cardID card.ID) (readmodel.Card, error) {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return readmodel.Card{}, err
	}
	publicID, err := w.cards.PublicID(ctx, cardID)
	if err != nil {
		return readmodel.Card{}, err
	}
	row, err := models.FindCard(ctx, exec, publicID.String())
	if errors.Is(err, sql.ErrNoRows) {
		return readmodel.Card{}, fmt.Errorf("%w: %s", ErrCardNotProjected, publicID)
	}
	if err != nil {
		return readmodel.Card{}, err
	}
	state, err := cardFromRow(row)
	if err != nil {
		return readmodel.Card{}, err
	}
	registeredBy, err := w.operators.Resolve(ctx, state.Metadata.RegisteredBy)
	if err != nil {
		return readmodel.Card{}, err
	}
	updatedBy, err := w.operators.Resolve(ctx, state.Metadata.UpdatedBy)
	if err != nil {
		return readmodel.Card{}, err
	}
	state.RegisteredBy, state.UpdatedBy = registeredBy, updatedBy
	// metadata の人は書くときに入れる値なので、Evolve が作る状態と同じく空にして返す（古い公開 ID を持ち回らないため）
	state.Metadata.RegisteredBy, state.Metadata.UpdatedBy = uuid.Nil, uuid.Nil
	return state, nil
}

// すべての列をイベントから作った値で書く
func (w *CardWriter) Upsert(ctx context.Context, state readmodel.Card) error {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return err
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
	metadata.RegisteredBy, metadata.UpdatedBy = registeredBy, updatedBy
	raw, err := json.Marshal(metadata)
	if err != nil {
		return err
	}
	row := &models.Card{
		CardID:       state.CardID.String(),
		CardType:     int16(state.CardType),
		Availability: string(state.Availability),
		Publication:  string(state.Publication),
		SortName:     state.SortName,
		Metadata:     raw,
	}
	return row.Upsert(ctx, exec, true,
		[]string{models.CardColumns.CardID},
		boil.Whitelist(models.CardColumns.CardType, models.CardColumns.Availability, models.CardColumns.Publication, models.CardColumns.SortName, models.CardColumns.Metadata),
		boil.Infer(),
	)
}

// 人は公開 ID のまま metadata に入っている（内部 ID への引き直しは Get がする）
func cardFromRow(row *models.Card) (readmodel.Card, error) {
	cardID, err := uuid.Parse(row.CardID)
	if err != nil {
		return readmodel.Card{}, err
	}
	cardType, err := readmodel.NewCardType(row.CardType)
	if err != nil {
		return readmodel.Card{}, err
	}
	availability, err := readmodel.NewAvailability(row.Availability)
	if err != nil {
		return readmodel.Card{}, err
	}
	publication, err := readmodel.NewPublication(row.Publication)
	if err != nil {
		return readmodel.Card{}, err
	}
	var metadata readmodel.CardMetadata
	if err := json.Unmarshal(row.Metadata, &metadata); err != nil {
		return readmodel.Card{}, fmt.Errorf("cards.metadata of %s: %w", row.CardID, err)
	}
	return readmodel.Card{CardID: cardID, CardType: cardType, Availability: availability, Publication: publication, SortName: row.SortName, Metadata: metadata}, nil
}
