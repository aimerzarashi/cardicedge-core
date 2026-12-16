package operator

// 紐づけるオペレーターは、メールアドレスの名簿から決まるのでコマンドに持たせない
type OperatorAccountLinkCommand struct {
	Account Account
	Email   Email
}
