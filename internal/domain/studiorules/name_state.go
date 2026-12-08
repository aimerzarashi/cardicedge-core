package studiorules

import "gitlab.com/aimerzarashi/diecardomain/core/internal/domain"

// 名前の名簿の State。entity と違い、始まり（初期状態）も自分のイベントも持たず、
// 読んだ名前のタグに付いたイベントを、どのルールのものでも集め直したもの。どの名前を読むかは、読む側が決める
type StudioRulesNameState struct {
	// 読んだ名前（比べ方をそろえた値）のうち、使っているルールがあるもの
	Users map[string]ID
	// 読んだ名前のタグの版（イベントが無ければ 0）。保存のときに Save へ渡し、Save がここから版を振る
	Versions domain.Versions
}

func (s StudioRulesNameState) GetVersions() domain.Versions {
	return s.Versions
}
