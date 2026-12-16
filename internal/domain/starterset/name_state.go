package starterset

// 名前を変える State（npcavatar.NPCAvatarRenameState と同じ形）
type StarterSetRenameState struct {
	Current Name
	// 新しい名前を今使っているスターターセット。誰も使っていなければ NameUsed が false
	NameUser ID
	NameUsed bool
}
