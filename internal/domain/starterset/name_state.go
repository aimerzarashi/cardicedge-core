package starterset

import "gitlab.com/aimerzarashi/diecardomain/core/internal/domain"

// 名前の名簿の State（card.CardNameState と同じ形）。1 つのスターターセット（StarterSetNameOwnerTag）と、読んだときは 1 つの名前
// （StarterSetNameTag）のタグで読んだイベントを集め直したもの。読んだタグの分だけが正しいので、それだけを持つ
type StarterSetNameState struct {
	// 読んだスターターセットの今の名前。名簿に載っていない・削除したなら Registered が false
	Current    Name
	Registered bool
	// 読んだスターターセットの最後の名前のイベントの位置（画面が見た時点より後に名前が変わったかを比べるため）
	Position int64
	// 読んだ名前を今使っているスターターセット。誰も使っていなければ Used が false
	User ID
	Used bool
	// 読んだタグの版（イベントが無ければ 0）と、読んだスターターセットの今の名前のタグの版。保存のときに Save へ渡し、Save がここから版を振る
	Versions domain.Versions
}

func (s StarterSetNameState) GetVersions() domain.Versions {
	return s.Versions
}
