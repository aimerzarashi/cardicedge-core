package starterset

import (
	"strconv"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

var (
	unlockPresetDecksSpecTagType = domain.NewTagType("StarterSetUnlockPresetDecksSpecTag")
	unlockBoardsSpecTagType      = domain.NewTagType("StarterSetUnlockBoardsSpecTag")
	unlockNPCAvatarsSpecTagType  = domain.NewTagType("StarterSetUnlockNPCAvatarsSpecTag")
	lifecycleTagType             = domain.NewTagType("StarterSetLifecycleTag")
	publicationTagType           = domain.NewTagType("StarterSetPublicationTag")
	nameTagType                  = domain.NewTagType("StarterSetNameTag")
	nameOwnerTagType             = domain.NewTagType("StarterSetNameOwnerTag")
)

// スターターセット 1 つの解放するプリセットデッキのタグ。解放するボード・NPC のアバターと分けるのは、別の操作（別の画面の欄）で変え、
// 互いに衝突させず revision も古くしないため（性能は衝突しない単位ごとに分ける。core#227 の決定 C）
func UnlockPresetDecksSpecTag(starterSetID ID) domain.Tag {
	return domain.NewTag(unlockPresetDecksSpecTagType, domain.NewTagValue(strconv.FormatInt(starterSetID.Int64(), 10)))
}

// スターターセット 1 つの解放するボードのタグ
func UnlockBoardsSpecTag(starterSetID ID) domain.Tag {
	return domain.NewTag(unlockBoardsSpecTagType, domain.NewTagValue(strconv.FormatInt(starterSetID.Int64(), 10)))
}

// スターターセット 1 つの解放する NPC のアバターのタグ
func UnlockNPCAvatarsSpecTag(starterSetID ID) domain.Tag {
	return domain.NewTag(unlockNPCAvatarsSpecTagType, domain.NewTagValue(strconv.FormatInt(starterSetID.Int64(), 10)))
}

// スターターセット 1 つのライフサイクルの状態（準備中・公開中・使用不可）のタグ
func LifecycleTag(starterSetID ID) domain.Tag {
	return domain.NewTag(lifecycleTagType, domain.NewTagValue(strconv.FormatInt(starterSetID.Int64(), 10)))
}

var publicationTagValue = domain.NewTagValue("published")

// すべてのスターターセットのうち、どれが公開中かの枠のタグ（公開中は同時に MaxPublished まで。core#227 の決定 J）。
// 値を 1 つに決めるのは、公開どうしが同じタグの版を取り合い、同時の公開で上限を超えないようにするため。
// 名前・割り当ての操作は読まないので、公開と使用不可の操作だけが互いに待つ
func PublicationTag() domain.Tag {
	return domain.NewTag(publicationTagType, publicationTagValue)
}

// 名前の名簿のうち、1 つの名前のタグ。比べ方をそろえた名前を値にする（card.NameTag と同じ理由）
func NameTag(name Name) domain.Tag {
	return domain.NewTag(nameTagType, domain.NewTagValue(domain.NormalizeName(name.String())))
}

// 名前の名簿のうち、1 つのスターターセットが持つ名前のタグ。割り当て・ライフサイクルの状態のタグと分ける理由は card.NameOwnerTag と同じ
func NameOwnerTag(starterSetID ID) domain.Tag {
	return domain.NewTag(nameOwnerTagType, domain.NewTagValue(strconv.FormatInt(starterSetID.Int64(), 10)))
}
