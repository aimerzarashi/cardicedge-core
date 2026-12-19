package readmodel

import "fmt"

// 使用可否の列と metadata の値。domain の Availability を使わないのは、read model の型を presentation 層に見せるため、
// ドメインの型への依存を持ち込まないように
type Availability string

const (
	AvailabilityAvailable   Availability = "available"
	AvailabilityUnavailable Availability = "unavailable"
)

// DB の列など、外から来た値を使用可否にする
func NewAvailability(value string) (Availability, error) {
	availability := Availability(value)
	switch availability {
	case AvailabilityAvailable, AvailabilityUnavailable:
		return availability, nil
	default:
		return "", fmt.Errorf("readmodel: unknown availability: %q", value)
	}
}

// 公開の列と metadata の値。ドメインが持つのは公開したことがあるかだけで、「変更あり」は最後の公開より後に
// 変更のイベントがあることを投影が数える（元の値に戻しても「変更あり」のまま。core#231）
type Publication string

const (
	PublicationUnpublished Publication = "unpublished"
	PublicationPublished   Publication = "published"
	PublicationChanged     Publication = "changed"
)

// DB の列など、外から来た値を公開の状態にする
func NewPublication(value string) (Publication, error) {
	publication := Publication(value)
	switch publication {
	case PublicationUnpublished, PublicationPublished, PublicationChanged:
		return publication, nil
	default:
		return "", fmt.Errorf("readmodel: unknown publication: %q", value)
	}
}

func (p Publication) afterChange() Publication {
	if p == PublicationUnpublished {
		return PublicationUnpublished
	}
	return PublicationChanged
}
