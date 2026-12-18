package starterset

import "slices"

// items のうち base に無いものを、items の順で返す
func missingFrom[T comparable](base, items []T) []T {
	var missing []T
	for _, item := range items {
		if !slices.Contains(base, item) {
			missing = append(missing, item)
		}
	}
	return missing
}

func duplicated[T comparable](items []T) bool {
	seen := make(map[T]bool, len(items))
	for _, item := range items {
		if seen[item] {
			return true
		}
		seen[item] = true
	}
	return false
}
