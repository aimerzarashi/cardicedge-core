package card

import (
	"strconv"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

var (
	specTagType         = domain.NewTagType("CardSpecTag")
	lifecycleTagType    = domain.NewTagType("CardLifecycleTag")
	availabilityTagType = domain.NewTagType("CardAvailabilityTag")
	publicationTagType  = domain.NewTagType("CardPublicationTag")
	nameTagType         = domain.NewTagType("CardNameTag")
	nameOwnerTagType    = domain.NewTagType("CardNameOwnerTag")
)

// カード 1 枚の性能（コスト・希少度・種類ごとの性能）の判断の境界。種類（クリーチャー・アイテム・スペル）によらない。
// ライフサイクルの状態と分けるのは、状態をほかの情報と依存させず、性能の変更と公開・使用不可を衝突させないため（core#223）
func SpecTag(cardID ID) domain.Tag {
	return domain.NewTag(specTagType, domain.NewTagValue(strconv.FormatInt(cardID.Int64(), 10)))
}

// カード 1 枚のライフサイクルの状態（登録・削除）のタグ
func LifecycleTag(cardID ID) domain.Tag {
	return domain.NewTag(lifecycleTagType, domain.NewTagValue(strconv.FormatInt(cardID.Int64(), 10)))
}

// カード 1 枚の使用可否のタグ。ライフサイクルと分けるのは、使用可否を変えても編集の画面を古くしないため（core#231）
func AvailabilityTag(cardID ID) domain.Tag {
	return domain.NewTag(availabilityTagType, domain.NewTagValue(strconv.FormatInt(cardID.Int64(), 10)))
}

// カード 1 枚の公開のタグ。書くのは公開だけ。ほかの面と分けるのは、公開は何度もするので、そのたびに編集の画面を古くしないため（core#231）
func PublicationTag(cardID ID) domain.Tag {
	return domain.NewTag(publicationTagType, domain.NewTagValue(strconv.FormatInt(cardID.Int64(), 10)))
}

// 名前の名簿のうち、1 つの名前の判断の境界。種類をまたいで 1 つの名簿にする（クリーチャーとアイテムで同じ名前を使えない）。
// 比べ方をそろえた名前を値にする（全角と半角・大文字と小文字だけが違う名前を、同じタグで取り合うため）
func NameTag(name Name) domain.Tag {
	return domain.NewTag(nameTagType, domain.NewTagValue(domain.NormalizeName(name.String())))
}

// 名前の名簿のうち、1 枚のカードが持つ名前の判断の境界（1 枚に名前は 1 つ）。名前を変えるときに、今の名前をこのタグだけで引く。
// SpecTag・LifecycleTag を使わないのは、性能・状態の変更と名前の変更を衝突させず、互いの revision も古くしないため
func NameOwnerTag(cardID ID) domain.Tag {
	return domain.NewTag(nameOwnerTagType, domain.NewTagValue(strconv.FormatInt(cardID.Int64(), 10)))
}

// 登録の revision のタグ。登録は画面の revision と比べないが、自分の entity のタグ（登録のイベントが書くライフサイクル・使用可否・
// 性能・名前の持ち主）を revision のタグにそろえる。名前のタグはほかのカードのイベントも載るので参照のタグ
func registrationRevisionTags(cardID ID) []domain.Tag {
	return []domain.Tag{LifecycleTag(cardID), AvailabilityTag(cardID), SpecTag(cardID), NameOwnerTag(cardID)}
}
