package stripper

import "sync"

// ExpandTracker records which --expand patterns matched the name of a symbol
// the stripper kept, across every file of a run: each file has its own
// Stripper, and the workers strip several files at once. The zero value is
// ready to use; a nil tracker records nothing.
type ExpandTracker struct {
	mu      sync.Mutex
	matched map[string]bool
}

// record notes that pattern matched a symbol name.
func (t *ExpandTracker) record(pattern string) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.matched == nil {
		t.matched = map[string]bool{}
	}
	t.matched[pattern] = true
}

// Unmatched returns the patterns, each once and in the given order, that
// matched no symbol name; empty patterns are left out, as they never match.
func (t *ExpandTracker) Unmatched(patterns []string) []string {
	var unmatched []string
	listed := map[string]bool{}
	for _, pattern := range patterns {
		if pattern == "" || listed[pattern] {
			continue
		}
		listed[pattern] = true
		if !t.matchedPattern(pattern) {
			unmatched = append(unmatched, pattern)
		}
	}
	return unmatched
}

func (t *ExpandTracker) matchedPattern(pattern string) bool {
	if t == nil {
		return false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.matched[pattern]
}
