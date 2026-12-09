package card

import (
	"strconv"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

var (
	cardTagType     = domain.NewTagType("CardTag")
	cardNameTagType = domain.NewTagType("CardNameTag")
)

// カード 1 枚の判断の境界。種類（クリーチャー・アイテム・スペル）によらない
func CardTag(cardID ID) domain.Tag {
	return domain.NewTag(cardTagType, domain.NewTagValue(strconv.FormatInt(cardID.Int64(), 10)))
}

// 名前の名簿の判断の境界。種類をまたいで 1 つの名簿にする（クリーチャーとアイテムで同じ名前を使えない）。
// 比べ方をそろえた名前を値にする（全角と半角・大文字と小文字だけが違う名前を、同じタグで取り合うため）
func CardNameTag(name Name) domain.Tag {
	return domain.NewTag(cardNameTagType, domain.NewTagValue(domain.NormalizeName(name.String())))
}
