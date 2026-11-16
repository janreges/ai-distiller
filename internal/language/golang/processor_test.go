package golang

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/janreges/ai-distiller/internal/ir"
	"github.com/janreges/ai-distiller/internal/processor"
)

func TestProcessWithOptions_PrivateShowsUnexported(t *testing.T) {
	src := "package p\n\n" +
		"func Exported() {}\n\n" +
		"func unexported() {}\n"
	// The options the CLI builds for the visibility flags
	// (internal/cli/root.go): with any non-public level on, each level that
	// is off is removed on its own.
	levels := func(public, protected, internal, private bool) processor.ProcessOptions {
		opts := processor.ProcessOptions{IncludeDocstrings: true, IncludeImports: true, IncludeFields: true, IncludeMethods: true}
		opts.RemovePublic = !public
		if public && !protected && !internal && !private {
			return opts
		}
		opts.IncludePrivate = private
		opts.RemovePrivateOnly = !private
		opts.RemoveProtectedOnly = !protected
		opts.RemoveInternalOnly = !internal
		return opts
	}
	names := func(opts processor.ProcessOptions) []string {
		file, err := NewProcessor().ProcessWithOptions(context.Background(), strings.NewReader(src), "p.go", opts)
		require.NoError(t, err)
		var got []string
		for _, node := range file.Children {
			if fn, ok := node.(*ir.DistilledFunction); ok {
				got = append(got, fn.Name)
			}
		}
		return got
	}

	// Go has no private level: --private=1 shows an unexported name as
	// --internal=1 does, and it goes only when both are off.
	assert.Equal(t, []string{"Exported"}, names(levels(true, false, false, false)), "default")
	assert.Equal(t, []string{"Exported", "unexported"}, names(levels(true, false, false, true)), "--private=1")
	assert.Equal(t, []string{"Exported", "unexported"}, names(levels(true, false, true, false)), "--internal=1")
	assert.Equal(t, []string{"Exported"}, names(levels(true, true, false, false)), "--protected=1")
	assert.Equal(t, []string{"unexported"}, names(levels(false, false, false, true)), "--public=0 --private=1")
}
