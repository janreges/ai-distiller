package golang

import (
	"context"
	"fmt"
	"io"
	"slices"

	"github.com/janreges/ai-distiller/internal/debug"
	"github.com/janreges/ai-distiller/internal/ir"
	"github.com/janreges/ai-distiller/internal/processor"
	"github.com/janreges/ai-distiller/internal/stripper"
)

// Processor handles Go source code processing
type Processor struct {
	processor.BaseProcessor
}

// NewProcessor creates a new Go processor
func NewProcessor() *Processor {
	return &Processor{
		BaseProcessor: processor.NewBaseProcessor(
			"go",
			"1.0.0",
			[]string{".go"},
		),
	}
}

// Process implements processor.LanguageProcessor
func (p *Processor) Process(ctx context.Context, reader io.Reader, filename string) (*ir.DistilledFile, error) {
	// Read source
	source, err := io.ReadAll(reader)
	if err != nil {
		return nil, fmt.Errorf("failed to read source: %w", err)
	}

	// Use AST parser
	parser := NewASTParser()
	return parser.ProcessSource(ctx, source, filename)
}

// ProcessWithOptions implements processor.LanguageProcessor
func (p *Processor) ProcessWithOptions(ctx context.Context, reader io.Reader, filename string, opts processor.ProcessOptions) (*ir.DistilledFile, error) {
	dbg := debug.FromContext(ctx).WithSubsystem("golang")
	defer dbg.Timing(debug.LevelDetailed, "ProcessWithOptions")()

	dbg.Logf(debug.LevelDetailed, "Processing %s with Go AST parser", filename)

	// First, process without stripping
	result, err := p.Process(ctx, reader, filename)
	if err != nil {
		return nil, err
	}

	// Dump raw IR at trace level
	debug.Lazy(ctx, debug.LevelTrace, func(d debug.Debugger) {
		d.Dump(debug.LevelTrace, "Raw Go IR before stripping", result)
	})

	// Apply stripping if any options are set
	stripperOpts := stripperOptions(opts)

	// Only strip if there's something to strip
	if stripperOpts.HasAnyOption() {
		dbg.Logf(debug.LevelDetailed, "Applying stripper with options: %+v", stripperOpts)

		s := stripper.New(stripperOpts)
		stripped := result.Accept(s)
		if strippedFile, ok := stripped.(*ir.DistilledFile); ok {
			keepConstTypes(result, strippedFile)
			keepGroupDocs(result, strippedFile, s)
			// Dump stripped IR at trace level
			debug.Lazy(ctx, debug.LevelTrace, func(d debug.Debugger) {
				d.Dump(debug.LevelTrace, "Stripped Go IR", strippedFile)
			})
			return strippedFile, nil
		}
	}

	return result, nil
}

// keepConstTypes gives a const of a group that repeats the expression of a
// spec the stripper removed (a const without a type or value: `PEMCipherDES`
// after a hidden `_ PEMCipher = iota`) the type of that spec, as go doc
// does (go/doc's filterSpecList), so that the type is not lost with the
// hidden spec: it prints `PEMCipherDES PEMCipher`. original is the file
// before stripping, stripped after; only the kept copies change.
func keepConstTypes(original, stripped *ir.DistilledFile) {
	kept := make(map[ir.Location]*ir.DistilledField)
	for _, node := range stripped.Children {
		if field, ok := node.(*ir.DistilledField); ok && field.DeclGroup != nil {
			kept[field.Location] = field
		}
	}
	var group *ir.Location
	var prevType *ir.TypeRef // the type a removed spec passes on
	for _, node := range original.Children {
		field, ok := node.(*ir.DistilledField)
		if !ok || field.DeclGroup == nil || !slices.Contains(field.Modifiers, ir.ModifierFinal) {
			continue
		}
		if group == nil || *group != *field.DeclGroup {
			group, prevType = field.DeclGroup, nil
		}
		implicit := field.Type == nil && field.DefaultValue == ""
		typ := field.Type
		if implicit && prevType != nil {
			typ = prevType
		}
		if shown, ok := kept[field.Location]; ok {
			if implicit && typ != nil {
				shown.Type = &ir.TypeRef{Name: typ.Name}
			}
			prevType = nil
		} else {
			prevType = typ
		}
	}
}

// keepGroupDocs puts back the doc of a const or var group whose first spec
// the stripper removed while a later one is left: the stripper drops a doc
// with the declaration after it (Stripper.visitChildList), but a group's doc
// is above "const (" and documents the whole group. It goes before the
// group's first node that is left, when s keeps it (--docstrings).
func keepGroupDocs(original, stripped *ir.DistilledFile, s ir.Visitor) {
	present := make(map[ir.Location]bool)
	for _, node := range stripped.Children {
		if c, ok := node.(*ir.DistilledComment); ok {
			present[c.Location] = true
		}
	}
	seen := make(map[ir.Location]bool)
	for i, node := range original.Children {
		field, ok := node.(*ir.DistilledField)
		if !ok || field.DeclGroup == nil || seen[*field.DeclGroup] {
			continue
		}
		group := *field.DeclGroup
		seen[group] = true
		// The group's doc, among the comments right before its first field
		// (the parser puts it there, before those of the first spec): the
		// doc comments above the keyword
		start := i
		for start > 0 && original.Children[start-1].GetNodeKind() == ir.KindComment {
			start--
		}
		var docs []ir.DistilledNode
		for _, n := range original.Children[start:i] {
			if c := n.(*ir.DistilledComment); c.IsDoc() && c.Location.StartLine > 0 && c.Location.EndLine < group.StartLine {
				docs = append(docs, c)
			}
		}
		if len(docs) == 0 || present[docs[0].GetLocation()] {
			continue
		}
		inGroup := func(n ir.DistilledNode) bool {
			f, ok := n.(*ir.DistilledField)
			return ok && f.DeclGroup != nil && *f.DeclGroup == group
		}
		if !slices.ContainsFunc(stripped.Children, inGroup) {
			continue // no spec of the group is left
		}
		// Before the group's first node left: a const or var of it, or a
		// comment inside it
		at := slices.IndexFunc(stripped.Children, func(n ir.DistilledNode) bool {
			loc := n.GetLocation()
			return inGroup(n) || n.GetNodeKind() == ir.KindComment && loc.StartLine > group.StartLine && loc.StartLine <= group.EndLine
		})
		var kept []ir.DistilledNode
		for _, doc := range docs {
			if visited := doc.Accept(s); visited != nil {
				kept = append(kept, visited)
			}
		}
		stripped.Children = slices.Insert(stripped.Children, at, kept...)
	}
}

// stripperOptions returns the stripper options of opts for Go. Go has no
// private level: the parser makes an unexported name internal
// (ASTParser.getVisibility), and --private=1 shows it as --internal=1 does,
// so it goes only when both flags are off.
func stripperOptions(opts processor.ProcessOptions) stripper.Options {
	options := opts.ToStripperOptions()
	if !options.RemovePrivateOnly {
		options.RemoveInternalOnly = false
	}
	return options
}
