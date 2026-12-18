package gamerule

import (
	"strconv"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

var (
	lifecycleTagType  = domain.NewTagType("GameRuleLifecycleTag")
	playerSpecTagType = domain.NewTagType("GameRulePlayerSpecTag")
	matchSpecTagType  = domain.NewTagType("GameRuleMatchSpecTag")
	nameTagType       = domain.NewTagType("GameRuleNameTag")
)

// 値を問わず種類だけで読むのは、既定のルールを登録するかの起動時の判断（一度でも登録したか）だけ
func LifecycleTagType() domain.TagType {
	return lifecycleTagType
}

// ルール 1 つのライフサイクルの境界。今は登録だけが付ける（存在の印。どの ID のリソースにも最低限持たせる。2026-12-12 オーナー）
func LifecycleTag(gameRuleID ID) domain.Tag {
	return domain.NewTag(lifecycleTagType, gameRuleIDValue(gameRuleID))
}

// ルール 1 つのプレイヤーの spec の境界
func PlayerSpecTag(gameRuleID ID) domain.Tag {
	return domain.NewTag(playerSpecTagType, gameRuleIDValue(gameRuleID))
}

// ルール 1 つの対戦の spec の境界
func MatchSpecTag(gameRuleID ID) domain.Tag {
	return domain.NewTag(matchSpecTagType, gameRuleIDValue(gameRuleID))
}

// 名前の名簿の判断の境界。比べ方をそろえた名前を値にする（全角と半角・大文字と小文字だけが違う名前を、同じタグで取り合うため）。
// メールアドレスと違い、隠す値ではないのでハッシュにしない
func NameTag(name Name) domain.Tag {
	return domain.NewTag(nameTagType, domain.NewTagValue(domain.NormalizeName(name.String())))
}

func gameRuleIDValue(gameRuleID ID) domain.TagValue {
	return domain.NewTagValue(strconv.FormatInt(gameRuleID.Int64(), 10))
}
