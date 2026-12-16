package starterset

// 公開の枠（StarterSetPublicationTag）を読む State。すべてのスターターセットの公開・使用不可を集め直した、今公開中のセットを持つ。
// 公開は今公開中のセットを数えて上限を確かめ、使用不可は自分が公開中かを確かめる

// 公開は、公開の枠のタグで読んだ、今公開中のスターターセットを数える（上限の判断。core#227 の決定 J）
type StarterSetPublishState struct {
	Status Status
	// 今公開中のスターターセット（公開した順）。ほかのスターターセットも含む
	PublishedStarterSetIDs []ID
}

// 使用不可のイベントは公開の枠のタグを持つので、公開の枠も読む（保存の条件にそのタグの版が要るため）
type StarterSetRetireState struct {
	Status                 Status
	PublishedStarterSetIDs []ID
}
