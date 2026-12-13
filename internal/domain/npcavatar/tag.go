package npcavatar

import (
	"strconv"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

var (
	npcAvatarDecksSpecTagType    = domain.NewTagType("NPCAvatarDecksSpecTag")
	npcAvatarMindsetsSpecTagType = domain.NewTagType("NPCAvatarMindsetsSpecTag")
	npcAvatarLifecycleTagType    = domain.NewTagType("NPCAvatarLifecycleTag")
	npcAvatarNameTagType         = domain.NewTagType("NPCAvatarNameTag")
	npcAvatarNameOwnerTagType    = domain.NewTagType("NPCAvatarNameOwnerTag")
)

// NPC のアバター 1 つの使うデッキの判断の境界。使う思考パターンと分けるのは、別の操作（別の画面の欄）で変え、
// 互いに衝突させず revision も古くしないため（性能は衝突しない単位ごとに分ける。core#226 の決定 C）
func NPCAvatarDecksSpecTag(npcAvatarID ID) domain.Tag {
	return domain.NewTag(npcAvatarDecksSpecTagType, domain.NewTagValue(strconv.FormatInt(npcAvatarID.Int64(), 10)))
}

// NPC のアバター 1 つの使う思考パターンの判断の境界
func NPCAvatarMindsetsSpecTag(npcAvatarID ID) domain.Tag {
	return domain.NewTag(npcAvatarMindsetsSpecTagType, domain.NewTagValue(strconv.FormatInt(npcAvatarID.Int64(), 10)))
}

// NPC のアバター 1 つのライフサイクルの状態（準備中・公開中・使用不可）の判断の境界
func NPCAvatarLifecycleTag(npcAvatarID ID) domain.Tag {
	return domain.NewTag(npcAvatarLifecycleTagType, domain.NewTagValue(strconv.FormatInt(npcAvatarID.Int64(), 10)))
}

// 名前の名簿のうち、1 つの名前の判断の境界。比べ方をそろえた名前を値にする（card.CardNameTag と同じ理由）
func NPCAvatarNameTag(name Name) domain.Tag {
	return domain.NewTag(npcAvatarNameTagType, domain.NewTagValue(domain.NormalizeName(name.String())))
}

// 名前の名簿のうち、1 つの NPC のアバターが持つ名前の判断の境界。性能・ライフサイクルの状態のタグと分ける理由は card.CardNameOwnerTag と同じ
func NPCAvatarNameOwnerTag(npcAvatarID ID) domain.Tag {
	return domain.NewTag(npcAvatarNameOwnerTagType, domain.NewTagValue(strconv.FormatInt(npcAvatarID.Int64(), 10)))
}
