package npcavatar

import "gitlab.com/aimerzarashi/diecardomain/core/internal/domain"

// 名前の名簿の State（card.CardNameState と同じ形）。1 つの NPC のアバター（NPCAvatarNameOwnerTag）と、読んだときは 1 つの名前
// （NPCAvatarNameTag）のタグで読んだイベントを集め直したもの。読んだタグの分だけが正しいので、それだけを持つ
type NPCAvatarNameState struct {
	// 読んだ NPC のアバターの今の名前。名簿に載っていない・削除したなら Registered が false
	Current    Name
	Registered bool
	// 読んだ NPC のアバターの最後の名前のイベントの位置（画面が見た時点より後に名前が変わったかを比べるため）
	Position int64
	// 読んだ名前を今使っている NPC のアバター。誰も使っていなければ Used が false
	User ID
	Used bool
	// 読んだタグの版（イベントが無ければ 0）と、読んだ NPC のアバターの今の名前のタグの版。保存のときに Save へ渡し、Save がここから版を振る
	Versions domain.Versions
}

func (s NPCAvatarNameState) GetVersions() domain.Versions {
	return s.Versions
}
