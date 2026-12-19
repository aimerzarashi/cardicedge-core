package domain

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
