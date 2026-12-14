package gamerule

// 名前を使っているルール。誰も使っていなければ Used が false
type GameRuleNameUserState struct {
	GameRuleID ID
	Used       bool
}
