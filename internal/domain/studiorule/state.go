package studiorule

// ライフサイクルの状態。状態ごとの型の和で、Decide が型で「無い」を見分ける（card・presetdeck と同じ形）。
// ルールは削除も公開も無いので、登録したかだけを持つ
type Lifecycle interface {
	// 以後のどの操作も受け付けない終わりの状態か
	IsTerminal() bool
}

// まだ登録されていない（initialState）
type Unregistered struct{}

func (Unregistered) IsTerminal() bool {
	return false
}

type Registered struct{}

func (Registered) IsTerminal() bool {
	return false
}

// 名前を使っているルール。誰も使っていなければ Used が false
type NameUserState struct {
	StudioRuleID ID
	Used         bool
}
