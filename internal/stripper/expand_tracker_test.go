package stripper

import (
	"sync"
	"testing"

	"github.com/janreges/ai-distiller/internal/ir"
	"github.com/stretchr/testify/assert"
)

// The tracker records every pattern that matched a kept symbol, across
// strippers that run at the same time, and nothing for a symbol the
// visibility options remove.
func TestExpandTrackerRecordsMatchedPatterns(t *testing.T) {
	tracker := &ExpandTracker{}
	opts := Options{
		RemoveImplementations: true,
		RemovePrivate:         true,
		ExpandSymbols:         []string{"Get*", "GetUser", "", "Store", "hidden", "Missing", "Get*"},
		ExpandTracker:         tracker,
	}
	file := &ir.DistilledFile{Children: []ir.DistilledNode{
		&ir.DistilledFunction{Name: "GetUser", Visibility: ir.VisibilityPublic, Implementation: "return u"},
		&ir.DistilledFunction{Name: "hidden", Visibility: ir.VisibilityPrivate, Implementation: "return 1"},
		&ir.DistilledClass{Name: "Store", Visibility: ir.VisibilityPublic},
	}}
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			file.Accept(New(opts))
		}()
	}
	wg.Wait()
	assert.Equal(t, []string{"hidden", "Missing"}, tracker.Unmatched(opts.ExpandSymbols))

	// Without a tracker shouldExpand still answers; a nil tracker matched nothing.
	assert.True(t, Options{ExpandSymbols: []string{"Get*"}}.shouldExpand("GetUser"))
	var none *ExpandTracker
	assert.Equal(t, []string{"Get*"}, none.Unmatched([]string{"Get*", ""}))
}
