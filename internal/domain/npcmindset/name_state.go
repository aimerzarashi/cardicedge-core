package npcmindset

// 名前を変える State（board.BoardRenameState と同じ形）
type NPCMindsetRenameState struct {
	Current Name
	// 新しい名前を今使っている思考パターン。誰も使っていなければ NameUsed が false
	NameUser ID
	NameUsed bool
}
