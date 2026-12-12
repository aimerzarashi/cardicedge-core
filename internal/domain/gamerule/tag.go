package gamerule

import (
	"strconv"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

var (
	gameRuleLifecycleTagType  = domain.NewTagType("GameRuleLifecycleTag")
	gameRulePlayerSpecTagType = domain.NewTagType("GameRulePlayerSpecTag")
	gameRuleMatchSpecTagType  = domain.NewTagType("GameRuleMatchSpecTag")
	gameRuleNameTagType       = domain.NewTagType("GameRuleNameTag")
)

// 値を問わず種類だけで読むのは、既定のルールを登録するかの起動時の判断（一度でも登録したか）だけ
func GameRuleLifecycleTagType() domain.TagType {
	return gameRuleLifecycleTagType
}

// ルール 1 つのライフサイクルの境界。今は登録だけが付ける（存在の印。どの ID のリソースにも最低限持たせる。2026-12-12 オーナー）
func GameRuleLifecycleTag(gameRuleID ID) domain.Tag {
	return domain.NewTag(gameRuleLifecycleTagType, gameRuleIDValue(gameRuleID))
}

// ルール 1 つのプレイヤーの spec の境界
func GameRulePlayerSpecTag(gameRuleID ID) domain.Tag {
	return domain.NewTag(gameRulePlayerSpecTagType, gameRuleIDValue(gameRuleID))
}

// ルール 1 つの対戦の spec の境界
func GameRuleMatchSpecTag(gameRuleID ID) domain.Tag {
	return domain.NewTag(gameRuleMatchSpecTagType, gameRuleIDValue(gameRuleID))
}

// 名前の名簿の判断の境界。比べ方をそろえた名前を値にする（全角と半角・大文字と小文字だけが違う名前を、同じタグで取り合うため）。
// メールアドレスと違い、隠す値ではないのでハッシュにしない
func GameRuleNameTag(name Name) domain.Tag {
	return domain.NewTag(gameRuleNameTagType, domain.NewTagValue(domain.NormalizeName(name.String())))
}

func gameRuleIDValue(gameRuleID ID) domain.TagValue {
	return domain.NewTagValue(strconv.FormatInt(gameRuleID.Int64(), 10))
}
