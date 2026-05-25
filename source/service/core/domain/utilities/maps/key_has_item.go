package maps

import "naokiagents/service/core/domain/utilities/array"

func KeyHasItem[K, V comparable](m map[K][]V, key K, value V) bool {
	items, exists := m[key]
	if !exists {
		return false
	}
	return array.Includes(items, value)
}
