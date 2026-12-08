package operator

// 紐づけるオペレーターは、メールアドレスの名簿から決まるのでコマンドに持たせない。
// メールアドレスの名簿は Decide の状態ではなく、判断の材料として渡す（Decide が扱う状態は (iss, sub) の名簿だけ）
type OperatorAccountLinkCommand struct {
	Account    Account
	Email      Email
	EmailState OperatorEmailState
}
