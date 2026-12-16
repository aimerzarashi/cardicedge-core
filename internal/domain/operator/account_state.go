package operator

// (iss, sub) の名簿の 1 つのアカウントの今。ログインのたびに、紐づけ済みかだけを安く読むのに使う
type OperatorAccountState struct {
	// 紐づいたオペレーター（Linked が false なら 0）
	Operator ID
	Linked   bool
}

// 紐づけの判断に要るものだけ。版と位置は持たない（境界が読んだイベントから集める）
type OperatorAccountLinkState struct {
	// アカウントの今。もう紐づいていれば、紐づけずにその相手を返す
	Account OperatorAccountState
	// メールアドレスの今
	EmailUser       ID
	EmailRegistered bool
	EmailLinked     bool
}
