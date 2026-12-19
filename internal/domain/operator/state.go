package operator

// ライフサイクルの状態。状態ごとの型の和で、Decide が型で「無い」を見分ける（card・presetdeck と同じ形）。
// オペレーターは削除が無いので、登録したかだけを持つ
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

// (iss, sub) の名簿の 1 つのアカウントの今。ログインのたびに、紐づけ済みかだけを安く読むのに使う
type AccountState struct {
	// 紐づいたオペレーター（Linked が false なら 0）
	Operator ID
	Linked   bool
}

// メールアドレスの名簿の 1 つのアドレスの今。名簿は entity と違い、始まりも自分のイベントも持たず、
// 読んだアドレスのタグに付いたイベントを、誰のものでも集め直したもの。登録と紐づけの State が中に使う
type emailRoster struct {
	// アドレスを使っているオペレーター（registered が false なら 0）
	user       ID
	registered bool
	// アカウントを紐づけたか。名簿のアドレスは 1 回だけ紐づけられる（README の「境界の決め方」）
	linked bool
}
