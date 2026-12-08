package operator

// 名簿に載せる中身（どのアドレスを誰が使うか）。名簿の State はキーを持たないので、アドレスもここに持つ
type OperatorEmailRegisterCommand struct {
	OperatorID ID
	Email      Email
}
