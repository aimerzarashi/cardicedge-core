// マスタ（studio が公開して game に渡すもの）に共通の語彙と、マスタどうしが参照するときの契約。
// イベント・状態・DCB の流れと、技術的な部品は置かない（何でも置く場所にしないため。2026-12-19 オーナー。core#231）
package master

import "fmt"

// マスタを使ってよいか（使用可否）。登録した直後は使用可で、公開したことがあるか・中身とは独立に行き来する。
// ほかの値と違ってパッケージごとに型を分けないのは、移り方の決まりが無い 2 つの値で、どのマスタでも同じ意味のため（core#231）
type Availability string

const (
	AvailabilityAvailable   Availability = "available"
	AvailabilityUnavailable Availability = "unavailable"
)

func NewAvailability(value string) (Availability, error) {
	availability := Availability(value)
	switch availability {
	case AvailabilityAvailable, AvailabilityUnavailable:
		return availability, nil
	default:
		return "", fmt.Errorf("%w: %q", ErrAvailabilityUnknown, value)
	}
}

func (a Availability) String() string {
	return string(a)
}

// 参照する側の公開が確かめる、参照先の状態。使用可否と公開を 1 つにまとめないのは、できない理由を分けて返すため
type PublishReference struct {
	// 登録済み（削除していない）で使用可
	Available bool
	// 公開したことがある
	Published bool
}
