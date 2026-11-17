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

	// Interfaces, enums and type aliases the output keeps count; a type the
	// visibility options remove (the public alias under --public=0), or a
	// class --public=0 empties of every member, does not.
	tracker = &ExpandTracker{}
	opts = Options{
		RemoveImplementations: true,
		RemovePublic:          true,
		ExpandSymbols:         []string{"Repo", "Status", "Id", "Emptied", "PublicId"},
		ExpandTracker:         tracker,
	}
	private := &ir.DistilledFunction{Name: "run", Visibility: ir.VisibilityPrivate}
	file = &ir.DistilledFile{Children: []ir.DistilledNode{
		&ir.DistilledInterface{Name: "Repo", Visibility: ir.VisibilityPublic, Children: []ir.DistilledNode{private}},
		&ir.DistilledEnum{Name: "Status", Visibility: ir.VisibilityPublic, Children: []ir.DistilledNode{private}},
		&ir.DistilledTypeAlias{Name: "Id", Visibility: ir.VisibilityPrivate},
		&ir.DistilledClass{Name: "Emptied", Visibility: ir.VisibilityPublic, Children: []ir.DistilledNode{
			&ir.DistilledFunction{Name: "Run", Visibility: ir.VisibilityPublic},
		}},
		&ir.DistilledTypeAlias{Name: "PublicId", Visibility: ir.VisibilityPublic},
	}}
	file.Accept(New(opts))
	assert.Equal(t, []string{"Emptied", "PublicId"}, tracker.Unmatched(opts.ExpandSymbols))

	// Without a tracker shouldExpand still answers; a nil tracker matched nothing.
	assert.True(t, Options{ExpandSymbols: []string{"Get*"}}.shouldExpand("GetUser"))
	var none *ExpandTracker
	assert.Equal(t, []string{"Get*"}, none.Unmatched([]string{"Get*", ""}))
}
