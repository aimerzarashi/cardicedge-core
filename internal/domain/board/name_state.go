package board

// 名前を変える State（grantdeck.GrantDeckRenameState と同じ形）
type BoardRenameState struct {
	Current Name
	// 新しい名前を今使っているボード。誰も使っていなければ NameUsed が false
	NameUser ID
	NameUsed bool
}
