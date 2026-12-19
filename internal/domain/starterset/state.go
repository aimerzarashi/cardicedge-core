package starterset

// ライフサイクル（システムの中にあるか）の状態。変えるのは登録と削除だけで、使用可否と、公開したことがあるかは別に持つ（core#231）。状態ごとの型の和で、Decide が型で「無い」「消えた」を見分ける
// 。ほかのリソースの判断も、スターターセットが使えるかを読むのに使いうる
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

// 削除した。名前は手放し済みで、同じ ID は二度と使えない
type Deleted struct{}

func (Deleted) IsTerminal() bool {
	return true
}

// 既にあるスターターセットを指す操作の入口の確かめ。削除したスターターセットは、登録していないのとは別のエラーにする
func requireRegistered(lifecycle Lifecycle) error {
	if lifecycle.IsTerminal() {
		return ErrStarterSetDeleted
	}
	if _, ok := lifecycle.(Registered); !ok {
		return ErrStarterSetNotFound
	}
	return nil
}
