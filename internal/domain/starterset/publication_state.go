package starterset

import "gitlab.com/aimerzarashi/diecardomain/core/internal/domain"

// 公開の枠の State（StarterSetPublicationTag の境界）。すべてのスターターセットの公開・使用不可を集め直した、今公開中のセット。
// 名簿と同じく始まりも自分のイベントも持たない
type StarterSetPublicationState struct {
	// 公開した順。使用不可にしたものは外す
	PublishedStarterSetIDs []ID
	// 読んだタグの版（イベントが無ければ 0）。保存のときに Save へ渡す
	Versions domain.Versions
}

func (s StarterSetPublicationState) GetVersions() domain.Versions {
	return s.Versions
}
