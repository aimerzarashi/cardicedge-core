package card

import "gitlab.com/aimerzarashi/diecardomain/core/internal/domain"

// 名前の名簿の State。entity と違い、始まり（初期状態）も自分のイベントも持たず、
// 1 枚のカード（CardNameOwnerTag）と 1 つの名前（CardNameTag）のタグで読んだイベントを集め直したもの。
// 読んだタグの分だけが正しい（ほかのカード・名前のイベントは一部しか読んでいない）ので、それだけを持つ
type CardNameState struct {
	// 読んだカードの今の名前。名簿に載っていなければ Registered が false
	Current    Name
	Registered bool
	// 読んだカードの最後の名前のイベントの位置（画面が見た時点より後に名前が変わったかを比べるため）
	Position int64
	// 読んだ名前を今使っているカード。誰も使っていなければ Used が false
	User ID
	Used bool
	// 読んだ 2 つのタグの版（イベントが無ければ 0）と、読んだカードの今の名前のタグの版。保存のときに Save へ渡し、Save がここから版を振る
	Versions domain.Versions
}

func (s CardNameState) GetVersions() domain.Versions {
	return s.Versions
}
