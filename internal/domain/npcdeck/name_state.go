package npcdeck

// 名前を変える State（grantdeck.GrantDeckRenameState と同じ形）
type NPCDeckRenameState struct {
	Current Name
	// 新しい名前を今使っている NPC のデッキ。誰も使っていなければ NameUsed が false
	NameUser ID
	NameUsed bool
}
