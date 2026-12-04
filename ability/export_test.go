package ability

// Registered lists every ability in the registry, in no particular order.
func Registered() []ID {
	ids := make([]ID, 0, len(abilities))
	for id := range abilities {
		ids = append(ids, id)
	}

	return ids
}
