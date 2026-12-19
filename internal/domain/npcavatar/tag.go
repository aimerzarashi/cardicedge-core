package npcavatar

import (
	"strconv"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

var (
	decksSpecTagType    = domain.NewTagType("NPCAvatarDecksSpecTag")
	mindsetsSpecTagType = domain.NewTagType("NPCAvatarMindsetsSpecTag")
	lifecycleTagType    = domain.NewTagType("NPCAvatarLifecycleTag")
	availabilityTagType = domain.NewTagType("NPCAvatarAvailabilityTag")
	publicationTagType  = domain.NewTagType("NPCAvatarPublicationTag")
	nameTagType         = domain.NewTagType("NPCAvatarNameTag")
	nameOwnerTagType    = domain.NewTagType("NPCAvatarNameOwnerTag")
)

// NPC のアバター 1 つの使うデッキの判断の境界。使う思考パターンと分けるのは、別の操作（別の画面の欄）で変え、
// 互いに衝突させず revision も古くしないため（性能は衝突しない単位ごとに分ける。core#226 の決定 C）
func DecksSpecTag(npcAvatarID ID) domain.Tag {
	return domain.NewTag(decksSpecTagType, domain.NewTagValue(strconv.FormatInt(npcAvatarID.Int64(), 10)))
}

// NPC のアバター 1 つの使う思考パターンの判断の境界
func MindsetsSpecTag(npcAvatarID ID) domain.Tag {
	return domain.NewTag(mindsetsSpecTagType, domain.NewTagValue(strconv.FormatInt(npcAvatarID.Int64(), 10)))
}

// NPC のアバター 1 つのライフサイクルの状態（登録・削除）のタグ
func LifecycleTag(npcAvatarID ID) domain.Tag {
	return domain.NewTag(lifecycleTagType, domain.NewTagValue(strconv.FormatInt(npcAvatarID.Int64(), 10)))
}

// NPC のアバター 1 つの使用可否のタグ。ライフサイクルと分けるのは、使用可否を変えても編集の画面を古くしないため（core#231）
func AvailabilityTag(npcAvatarID ID) domain.Tag {
	return domain.NewTag(availabilityTagType, domain.NewTagValue(strconv.FormatInt(npcAvatarID.Int64(), 10)))
}

// NPC のアバター 1 つの公開のタグ。書くのは公開だけ。ほかの面と分けるのは、公開は何度もするので、そのたびに編集の画面を古くしないため（core#231）
func PublicationTag(npcAvatarID ID) domain.Tag {
	return domain.NewTag(publicationTagType, domain.NewTagValue(strconv.FormatInt(npcAvatarID.Int64(), 10)))
}

// 名前の名簿のうち、1 つの名前の判断の境界。比べ方をそろえた名前を値にする（card.NameTag と同じ理由）
func NameTag(name Name) domain.Tag {
	return domain.NewTag(nameTagType, domain.NewTagValue(domain.NormalizeName(name.String())))
}

// 名前の名簿のうち、1 つの NPC のアバターが持つ名前の判断の境界。性能・ライフサイクルの状態のタグと分ける理由は card.NameOwnerTag と同じ
func NameOwnerTag(npcAvatarID ID) domain.Tag {
	return domain.NewTag(nameOwnerTagType, domain.NewTagValue(strconv.FormatInt(npcAvatarID.Int64(), 10)))
}
