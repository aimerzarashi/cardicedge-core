package studiorule

// 名前を使っているルール。誰も使っていなければ Used が false
type StudioRuleNameUserState struct {
	StudioRuleID ID
	Used         bool
}
