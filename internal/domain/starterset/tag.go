package starterset

import (
	"strconv"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

var (
	starterSetGrantDecksSpecTagType       = domain.NewTagType("StarterSetGrantDecksSpecTag")
	starterSetUnlockBoardsSpecTagType     = domain.NewTagType("StarterSetUnlockBoardsSpecTag")
	starterSetUnlockNPCAvatarsSpecTagType = domain.NewTagType("StarterSetUnlockNPCAvatarsSpecTag")
	starterSetLifecycleTagType            = domain.NewTagType("StarterSetLifecycleTag")
	starterSetPublicationTagType          = domain.NewTagType("StarterSetPublicationTag")
	starterSetNameTagType                 = domain.NewTagType("StarterSetNameTag")
	starterSetNameOwnerTagType            = domain.NewTagType("StarterSetNameOwnerTag")
)

// スターターセット 1 つの配るデッキの判断の境界。解放するボード・NPC のアバターと分けるのは、別の操作（別の画面の欄）で変え、
// 互いに衝突させず revision も古くしないため（性能は衝突しない単位ごとに分ける。core#227 の決定 C）
func StarterSetGrantDecksSpecTag(starterSetID ID) domain.Tag {
	return domain.NewTag(starterSetGrantDecksSpecTagType, domain.NewTagValue(strconv.FormatInt(starterSetID.Int64(), 10)))
}

// スターターセット 1 つの解放するボードの判断の境界
func StarterSetUnlockBoardsSpecTag(starterSetID ID) domain.Tag {
	return domain.NewTag(starterSetUnlockBoardsSpecTagType, domain.NewTagValue(strconv.FormatInt(starterSetID.Int64(), 10)))
}

// スターターセット 1 つの解放する NPC のアバターの判断の境界
func StarterSetUnlockNPCAvatarsSpecTag(starterSetID ID) domain.Tag {
	return domain.NewTag(starterSetUnlockNPCAvatarsSpecTagType, domain.NewTagValue(strconv.FormatInt(starterSetID.Int64(), 10)))
}

// スターターセット 1 つのライフサイクルの状態（準備中・公開中・使用不可）の判断の境界
func StarterSetLifecycleTag(starterSetID ID) domain.Tag {
	return domain.NewTag(starterSetLifecycleTagType, domain.NewTagValue(strconv.FormatInt(starterSetID.Int64(), 10)))
}

var publicationTagValue = domain.NewTagValue("published")

// すべてのスターターセットのうち、どれが公開中かの判断の境界（公開中は同時に MaxPublished まで。core#227 の決定 J）。
// 値を 1 つに決めるのは、公開どうしが同じタグの版を取り合い、同時の公開で上限を超えないようにするため。
// 名前・割り当ての操作は読まないので、公開と使用不可の操作だけが互いに待つ
func StarterSetPublicationTag() domain.Tag {
	return domain.NewTag(starterSetPublicationTagType, publicationTagValue)
}

// 名前の名簿のうち、1 つの名前の判断の境界。比べ方をそろえた名前を値にする（card.CardNameTag と同じ理由）
func StarterSetNameTag(name Name) domain.Tag {
	return domain.NewTag(starterSetNameTagType, domain.NewTagValue(domain.NormalizeName(name.String())))
}

// 名前の名簿のうち、1 つのスターターセットが持つ名前の判断の境界。割り当て・ライフサイクルの状態のタグと分ける理由は card.CardNameOwnerTag と同じ
func StarterSetNameOwnerTag(starterSetID ID) domain.Tag {
	return domain.NewTag(starterSetNameOwnerTagType, domain.NewTagValue(strconv.FormatInt(starterSetID.Int64(), 10)))
}
