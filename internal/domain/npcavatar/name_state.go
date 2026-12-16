package npcavatar

// 名前を変える State（npcdeck.NPCDeckRenameState と同じ形）
type NPCAvatarRenameState struct {
	Current Name
	// 新しい名前を今使っている NPC のアバター。誰も使っていなければ NameUsed が false
	NameUser ID
	NameUsed bool
}
