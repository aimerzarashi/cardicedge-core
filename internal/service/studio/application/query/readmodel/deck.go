package readmodel

import (
	"maps"
	"time"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck"
)

// preset_decks・npc_decks の 1 行。個別の列（SortName・Availability・Publication・TotalCount）は並べ替え・絞り込み用、Metadata は表示用
type Deck struct {
	DeckID       uuid.UUID
	SortName     string
	Availability Availability
	Publication  Publication
	Metadata     DeckMetadata
	// イベントはオペレーターを内部 ID で持つため、内部 ID で持ち、書くときに公開 ID に引き直す
	RegisteredBy operator.ID
	UpdatedBy    operator.ID
	// 入れたカードと枚数（0 のカードは持たない）。イベントはカードを内部 ID で持つため、書くときに repository が公開 ID に
	// 引き直して Metadata.Cards にする
	Cards map[card.ID]int
	// デッキが削除された。DB には持たず、投影が行を消すかを決めるのに使う
	Deleted bool
}

// 日時はイベントの発生時刻から作る（DB の現在時刻は使わない）
type DeckMetadata struct {
	ID           uuid.UUID    `json:"id"`
	Name         string       `json:"name"`
	Availability Availability `json:"availability"`
	Publication  Publication  `json:"publication"`
	// 画面が変える操作に渡す値。デッキのタグか、そのデッキの名前の名簿のイベントの最後の位置（domain_events.id）。
	// 名前の変更のコマンドは名前の名簿を、ほかのコマンドはデッキのタグを読んで比べるので、どちらでも進める
	Revision int64 `json:"revision"`
	// 投影では空のまま。書くときに repository が Cards から入れる（公開 ID の順）。カード名・種類は書き写さない
	Cards        []DeckCard `json:"cards"`
	RegisteredAt time.Time  `json:"registered_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
	// 投影では空のまま。書くときに repository が RegisteredBy・UpdatedBy から公開 ID を入れる
	RegisteredBy uuid.UUID `json:"registered_by"`
	UpdatedBy    uuid.UUID `json:"updated_by"`
}

type DeckCard struct {
	CardID uuid.UUID `json:"card_id"`
	Count  int       `json:"count"`
}

func (state Deck) TotalCount() int {
	total := 0
	for _, count := range state.Cards {
		total += count
	}
	return total
}

// プリセットデッキのイベントだけを扱い、ほかは状態をそのまま返す。登録は空の状態に当てて行を作る。position はイベントの位置
func (state Deck) EvolvePresetDeck(position int64, event domain.Event) Deck {
	occurredAt := event.GetMeta().OccurredAt
	switch e := event.(type) {
	case *presetdeck.RegisteredEvent:
		state = registeredDeck(e.PublicID, e.Name.String(), position, occurredAt, e.RegisteredByOperatorID)
	case *presetdeck.NameChangedEvent:
		state = state.nameChanged(e.Name.String(), position, occurredAt, e.ChangedByOperatorID)
	case *presetdeck.CardCountsChangedEvent:
		deltas := make(map[card.ID]int, len(e.Changes))
		for _, change := range e.Changes {
			deltas[change.CardID] += change.Delta
		}
		state = state.cardCountsChanged(deltas, position, occurredAt, e.ChangedByOperatorID)
	case *presetdeck.PublishedEvent:
		state = state.published(position, occurredAt, e.PublishedByOperatorID)
	case *presetdeck.AvailabilityChangedEvent:
		state = state.availabilityChanged(Availability(e.Availability), position, occurredAt, e.ChangedByOperatorID)
	case *presetdeck.DeletedEvent:
		state.Deleted = true
	}
	return state
}

// 当て方は EvolvePresetDeck と同じ
func (state Deck) EvolveNPCDeck(position int64, event domain.Event) Deck {
	occurredAt := event.GetMeta().OccurredAt
	switch e := event.(type) {
	case *npcdeck.RegisteredEvent:
		state = registeredDeck(e.PublicID, e.Name.String(), position, occurredAt, e.RegisteredByOperatorID)
	case *npcdeck.NameChangedEvent:
		state = state.nameChanged(e.Name.String(), position, occurredAt, e.ChangedByOperatorID)
	case *npcdeck.CardCountsChangedEvent:
		deltas := make(map[card.ID]int, len(e.Changes))
		for _, change := range e.Changes {
			deltas[change.CardID] += change.Delta
		}
		state = state.cardCountsChanged(deltas, position, occurredAt, e.ChangedByOperatorID)
	case *npcdeck.PublishedEvent:
		state = state.published(position, occurredAt, e.PublishedByOperatorID)
	case *npcdeck.AvailabilityChangedEvent:
		state = state.availabilityChanged(Availability(e.Availability), position, occurredAt, e.ChangedByOperatorID)
	case *npcdeck.DeletedEvent:
		state.Deleted = true
	}
	return state
}

func registeredDeck(publicID uuid.UUID, name string, position int64, occurredAt time.Time, by operator.ID) Deck {
	return Deck{
		DeckID:       publicID,
		Availability: AvailabilityAvailable,
		Publication:  PublicationUnpublished,
		SortName:     domain.NormalizeName(name),
		Metadata: DeckMetadata{
			ID: publicID, Name: name, Availability: AvailabilityAvailable, Publication: PublicationUnpublished,
			Revision: position, RegisteredAt: occurredAt, UpdatedAt: occurredAt,
		},
		RegisteredBy: by,
		UpdatedBy:    by,
		Cards:        map[card.ID]int{},
	}
}

func (state Deck) nameChanged(name string, position int64, occurredAt time.Time, by operator.ID) Deck {
	state.SortName = domain.NormalizeName(name)
	state.Metadata.Name = name
	return state.changed(position, occurredAt, by)
}

// 状態を書き換えないよう、カードの一覧は写してから変える
func (state Deck) cardCountsChanged(deltas map[card.ID]int, position int64, occurredAt time.Time, by operator.ID) Deck {
	cards := maps.Clone(state.Cards)
	for cardID, delta := range deltas {
		if count := cards[cardID] + delta; count <= 0 {
			delete(cards, cardID)
		} else {
			cards[cardID] = count
		}
	}
	state.Cards = cards
	return state.changed(position, occurredAt, by)
}

func (state Deck) availabilityChanged(availability Availability, position int64, occurredAt time.Time, by operator.ID) Deck {
	state.Availability = availability
	state.Metadata.Availability = availability
	return state.changed(position, occurredAt, by)
}

// 公開も revision を進める（画面は、操作が返した revision まで投影が追いつくのを待つため）
func (state Deck) published(position int64, occurredAt time.Time, by operator.ID) Deck {
	state = state.changed(position, occurredAt, by)
	state.Publication = PublicationPublished
	state.Metadata.Publication = PublicationPublished
	return state
}

// 変えた操作の位置・日時・人を残す
func (state Deck) changed(position int64, occurredAt time.Time, by operator.ID) Deck {
	state.Publication = state.Publication.afterChange()
	state.Metadata.Publication = state.Publication
	state.Metadata.Revision = position
	state.Metadata.UpdatedAt = occurredAt
	state.UpdatedBy = by
	return state
}
