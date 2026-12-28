package game

import (
	"cmp"
	"iter"
	"maps"
	"slices"
)

// inOrder goes over m by key, unlike the map itself, which has no order: what a
// battle does must not depend on chance. As with the map, an entry deleted on
// the way is not gone to; one added on the way is not either.
func inOrder[K cmp.Ordered, V any](m map[K]V) iter.Seq2[K, V] {
	return func(yield func(K, V) bool) {
		for _, k := range slices.Sorted(maps.Keys(m)) {
			v, ok := m[k]
			if ok && !yield(k, v) {
				return
			}
		}
	}
}
