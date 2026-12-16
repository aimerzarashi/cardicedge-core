package grantdeck

// 名前を変える State（card.CardRenameState と同じ形）
type GrantDeckRenameState struct {
	Current Name
	// 新しい名前を今使っている配布デッキ。誰も使っていなければ NameUsed が false
	NameUser ID
	NameUsed bool
}
