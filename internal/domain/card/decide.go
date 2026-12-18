package card

// 発行した ID が未登録でなければ、コードの誤り（ID は登録のたびに新しく発行する）
func checkRegistration(lifecycle Lifecycle, nameUsed bool) error {
	if _, ok := lifecycle.(Unregistered); !ok {
		return ErrInvalidCardState
	}
	if nameUsed {
		return ErrCardNameAlreadyRegistered
	}
	return nil
}
