package domain

// 参照する側の公開が確かめる、参照先の状態。使用可否と公開を 1 つにまとめないのは、できない理由を分けて返すため
type PublishReference struct {
	// 登録済み（削除していない）で使用可
	Available bool
	// 公開したことがある
	Published bool
}
