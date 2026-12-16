package card

// 名前の変更の State。版・位置は持たない（変える前の名前のタグの版は、境界がカードの名前のイベントのタグから集める。core#228）
type CardRenameState struct {
	// 変えるカードの今の名前
	Current Name
	// 新しい名前を今使っているカード。誰も使っていなければ NameUsed が false
	NameUser ID
	NameUsed bool
}

// 名前の名簿を、1 枚のカード（CardNameOwnerTag）と 1 つの名前（CardNameTag）のタグで読んだイベントから集め直したもの。
// entity と違い、始まりも自分のイベントも持たない。読んだタグの分だけが正しい（ほかのカード・名前のイベントは一部しか読んでいない）
type nameRoster struct {
	// 読んだカードの今の名前。名簿に載っていなければ registered が false
	current    Name
	registered bool
	// 読んだ名前を今使っているカード。誰も使っていなければ used が false
	user ID
	used bool
}
