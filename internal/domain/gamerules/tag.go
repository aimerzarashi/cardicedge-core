package gamerules

import (
	"strconv"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

var (
	gameRulesTagType     = domain.NewTagType("GameRulesTag")
	gameRulesNameTagType = domain.NewTagType("GameRulesNameTag")
)

// 値を問わず種類だけで読むのは、既定のルールを登録するかの起動時の判断（一度でも登録したか）だけ
func GameRulesTagType() domain.TagType {
	return gameRulesTagType
}

// ルール 1 つの判断の境界
func GameRulesTag(gameRulesID ID) domain.Tag {
	return domain.NewTag(gameRulesTagType, domain.NewTagValue(strconv.FormatInt(gameRulesID.Int64(), 10)))
}

// 名前の名簿の判断の境界。比べ方をそろえた名前を値にする（全角と半角・大文字と小文字だけが違う名前を、同じタグで取り合うため）。
// メールアドレスと違い、隠す値ではないのでハッシュにしない
func GameRulesNameTag(name Name) domain.Tag {
	return domain.NewTag(gameRulesNameTagType, domain.NewTagValue(domain.NormalizeName(name.String())))
}
