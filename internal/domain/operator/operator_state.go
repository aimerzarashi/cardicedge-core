package operator

// 登録の判断に要るものだけ。版と位置は持たない（境界が読んだイベントから集める）
type OperatorRegisterState struct {
	// 発行した ID で、もう登録のイベントがあるか（発行したばかりの ID なので、あれば壊れた記録）
	Registered bool
	// メールアドレスを、もうほかのオペレーターが使っているか
	EmailUsed bool
}
