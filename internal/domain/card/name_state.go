package card

import "gitlab.com/aimerzarashi/diecardomain/core/internal/domain"

// 名前の名簿の State。entity と違い、始まり（初期状態）も自分のイベントも持たず、
// 読んだ名前のタグに付いたイベントを、どのカードのものでも集め直したもの。どの名前を読むかは、読む側が決める
type CardNameState struct {
	// 読んだ名前（比べ方をそろえた値）のうち、使っているカードがあるもの
	Users map[string]ID
	// 読んだ名前のタグの版（イベントが無ければ 0）。保存のときに Save へ渡し、Save がここから版を振る
	Versions domain.Versions
}

func (s CardNameState) GetVersions() domain.Versions {
	return s.Versions
}
