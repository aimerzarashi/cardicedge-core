package command

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/gamerule"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/input"
)

// 配布デッキと NPC のデッキの、カードの枚数の入力の確かめ方を共有する（デッキに入れるカードの決まりを 2 か所に書き写さないため）。
// カードのライフサイクルの状態はここでは読まない（新しく入れるカードが公開中かは、デッキの判断が読むタグで読んで決める。
// 配布デッキ・NPC のデッキとも core#228 から）

// 変えるカードだけの、その枚数にする入力（変えないカードは含めなくてよい）
type CardCountInput struct {
	CardID uuid.UUID
	Count  int
}

// 入力を確かめた後の、枚数を決めるカードと外すカード（入力の 0）。
// 0 は枚数ではなく「デッキから外す」操作なので、DeckQuantity（1 以上）にはせず、入力を読むここで分ける
type cardCountRequest struct {
	set    map[card.ID]card.DeckQuantity
	remove []card.ID
	// カードごとの入力の項目名（cards.<番号>.cardId）。判断がカードを断ったときに、入力の誤りに写すため
	fields map[card.ID]string
}

// 枚数を決めるカード（カードの ID の順）
func (r cardCountRequest) setCardIDs() []card.ID {
	return slices.Sorted(maps.Keys(r.set))
}

// 判断が断ったカードを、それぞれの入力の項目の誤りにする
func (r cardCountRequest) unavailable(cardIDs []card.ID) input.Errors {
	invalid := make(input.Errors, 0, len(cardIDs))
	for _, cardID := range cardIDs {
		invalid = append(invalid, &input.Unavailable{Field: r.fields[cardID]})
	}
	return invalid
}

// 誤りは最初の 1 つで止めず、まとめて input.Errors で返す。項目名は cards.<番号>.cardId のように一覧の位置を含める。
// 一覧が長すぎるときは、1 件ずつの確かめをせずに返す（存在しない ID を大量に送られても、その数だけ処理しないため）。
// カードがあるかは識別子で確かめる（カードは消せないので、確かめた後に無くならない）
func parseCardCounts(
	ctx context.Context, cards domain.Identifier[card.ID], matchSpec gamerule.MatchSpec, inputs []CardCountInput,
) (cardCountRequest, error) {
	if len(inputs) > matchSpec.TotalCardCount.Int() {
		return cardCountRequest{}, input.Errors{&input.OutOfRange{
			Field: "cards",
			Min:   0,
			Max:   matchSpec.TotalCardCount.Int(),
		}}
	}
	publicIDs := make([]uuid.UUID, 0, len(inputs))
	for _, requested := range inputs {
		publicIDs = append(publicIDs, requested.CardID)
	}
	resolved, err := cards.ResolveAll(ctx, publicIDs)
	if err != nil {
		return cardCountRequest{}, err
	}
	invalid := input.Errors{}
	set := make(map[card.ID]card.DeckQuantity, len(inputs))
	var remove []card.ID
	fields := make(map[card.ID]string, len(inputs))
	seen := make(map[uuid.UUID]bool, len(inputs))
	for i, requested := range inputs {
		cardField := fmt.Sprintf("cards.%d.cardId", i)
		if seen[requested.CardID] {
			invalid = append(invalid, &input.Duplicated{Field: cardField})
		}
		seen[requested.CardID] = true
		cardID, found := resolved[requested.CardID]
		if !found {
			invalid = append(invalid, &input.NotFound{Field: cardField})
		}
		fields[cardID] = cardField
		if requested.Count == 0 {
			remove = append(remove, cardID)
			continue
		}
		quantity, err := card.NewDeckQuantity(requested.Count, matchSpec.MaxCardDuplicates)
		if errors.Is(err, card.ErrQuantityNotPositive) || errors.Is(err, card.ErrDeckQuantityOverMax) {
			invalid = append(invalid, &input.OutOfRange{
				Field: fmt.Sprintf("cards.%d.count", i),
				Min:   0,
				Max:   matchSpec.MaxCardDuplicates.Int(),
			})
		} else if err != nil {
			return cardCountRequest{}, err
		}
		set[cardID] = quantity
	}
	if len(invalid) > 0 {
		return cardCountRequest{}, invalid
	}
	return cardCountRequest{set: set, remove: remove, fields: fields}, nil
}
