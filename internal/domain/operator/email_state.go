package operator

// メールアドレスの名簿の 1 つのアドレスの今。名簿は entity と違い、始まりも自分のイベントも持たず、
// 読んだアドレスのタグに付いたイベントを、誰のものでも集め直したもの。登録と紐づけの State が中に使う
type emailRoster struct {
	// アドレスを使っているオペレーター（registered が false なら 0）
	user       ID
	registered bool
	// アカウントを紐づけたか。名簿のアドレスは 1 回だけ紐づけられる（README の「境界の決め方」）
	linked bool
}
