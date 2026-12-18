package starterset

// ライフサイクル（登録・公開・使用不可・削除）の状態。状態ごとの型の和で、Decide が型で「無い」「消えた」を見分ける
// （有るかを bool で持つと、無いときの Status が意味の無い値になるため）。ほかのリソースの判断も、スターターセットが使えるかを読むのに使いうる
type Lifecycle interface {
	// 以後のどの操作も受け付けない終わりの状態か
	IsTerminal() bool
}

// まだ登録されていない（initialState）
type Unregistered struct{}

func (Unregistered) IsTerminal() bool {
	return false
}

type Registered struct {
	Status Status
}

func (Registered) IsTerminal() bool {
	return false
}

// 削除した。名前は手放し済みで、同じ ID は二度と使えない
type Deleted struct{}

func (Deleted) IsTerminal() bool {
	return true
}

// 既にあるスターターセットを指す操作の入口の確かめ。削除したスターターセットは、登録していないのとは別のエラーにする
func requireRegistered(lifecycle Lifecycle) (Registered, error) {
	if lifecycle.IsTerminal() {
		return Registered{}, ErrStarterSetDeleted
	}
	registered, ok := lifecycle.(Registered)
	if !ok {
		return Registered{}, ErrStarterSetNotFound
	}
	return registered, nil
}
