package npcmindset

import "gitlab.com/aimerzarashi/diecardomain/core/internal/domain"

// 名前の名簿の State（card.CardNameState と同じ形）。1 つの思考パターン（NPCMindsetNameOwnerTag）と、読んだときは 1 つの名前
// （NPCMindsetNameTag）のタグで読んだイベントを集め直したもの。読んだタグの分だけが正しいので、それだけを持つ
type NPCMindsetNameState struct {
	// 読んだ思考パターンの今の名前。名簿に載っていない・削除したなら Registered が false
	Current    Name
	Registered bool
	// 読んだ思考パターンの最後の名前のイベントの位置（画面が見た時点より後に名前が変わったかを比べるため）
	Position int64
	// 読んだ名前を今使っている思考パターン。誰も使っていなければ Used が false
	User ID
	Used bool
	// 読んだタグの版（イベントが無ければ 0）と、読んだ思考パターンの今の名前のタグの版。保存のときに Save へ渡し、Save がここから版を振る
	Versions domain.Versions
}

func (s NPCMindsetNameState) GetVersions() domain.Versions {
	return s.Versions
}
