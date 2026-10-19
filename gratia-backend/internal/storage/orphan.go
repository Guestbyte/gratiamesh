package storage

// OrphanKeys returns listed object keys that are not in the referenced set,
// capped so one reconcile pass cannot delete an unbounded prefix.
func OrphanKeys(listed, referenced []string, cap int) []string {
	if cap <= 0 {
		return nil
	}
	known := make(map[string]struct{}, len(referenced))
	for _, key := range referenced {
		if key == "" {
			continue
		}
		known[key] = struct{}{}
	}
	var out []string
	seen := map[string]struct{}{}
	for _, key := range listed {
		if key == "" {
			continue
		}
		if _, ok := known[key]; ok {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, key)
		if len(out) >= cap {
			break
		}
	}
	return out
}

// MissingKeys returns referenced keys that were not found in the store.
func MissingKeys(referenced []string, exists func(string) bool, cap int) []string {
	if cap <= 0 || exists == nil {
		return nil
	}
	var out []string
	for _, key := range referenced {
		if key == "" || exists(key) {
			continue
		}
		out = append(out, key)
		if len(out) >= cap {
			break
		}
	}
	return out
}
