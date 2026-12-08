package operator

import "gitlab.com/aimerzarashi/diecardomain/core/internal/domain"

// メールアドレスの名簿の State。entity と違い、始まり（初期状態）も自分のイベントも持たず、
// 読んだメールアドレスのタグに付いたイベントを、誰のものでも集め直したもの。どのアドレスを読むかは、読む側が決める
type OperatorEmailState struct {
	// 読んだアドレスのうち、使っているオペレーターがいるもの
	Users map[Email]ID
	// 読んだアドレスのうち、アカウントを紐づけたもの。名簿のアドレスは 1 回だけ紐づけられる（README の「境界の決め方」）
	Linked map[Email]bool
	// 読んだメールアドレスのタグの版（イベントが無ければ 0）。保存のときに Save へ渡し、Save がここから版を振る
	Versions domain.Versions
}

func (s OperatorEmailState) GetVersions() domain.Versions {
	return s.Versions
}
