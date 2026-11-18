package golang

import (
	"context"
	"fmt"
	"go/scanner"
	"go/token"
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
			keepGroupDocs(result, strippedFile, s)
			keepSpecComments(result, strippedFile, s)
			// After keepSpecComments, which ties a name left to its spec by
			// the Spec they share; this one may give it a copy
			keepRepeatedConsts(result, strippedFile)
			hideSpecNames(strippedFile)
			// Dump stripped IR at trace level
			debug.Lazy(ctx, debug.LevelTrace, func(d debug.Debugger) {
				d.Dump(debug.LevelTrace, "Stripped Go IR", strippedFile)
			})
			return strippedFile, nil
		}
	}

	return result, nil
}

// keepSpecComments puts back the comments of a const or var spec with
// several names that the stripper dropped with a removed name of it while
// another is left. The stripper drops the comments before a node with it
// (Stripper.visitChildList), and the parser puts the spec's doc before its
// first name, a comment in a value before the name it is assigned to and
// the one at the end of the spec's line before its last name; but the spec
// prints whole, on one line, so they belong to the names left. Each comes
// back in its place, when s keeps it (--comments, --docstrings). original
// is the file before stripping, stripped after; Spec still ties a name
// left to its spec.
func keepSpecComments(original, stripped *ir.DistilledFile, s ir.Visitor) {
	kept := make(map[ir.Location]ir.DistilledNode)
	left := make(map[*ir.DeclSpec]int)
	for _, node := range stripped.Children {
		kept[node.GetLocation()] = node
		if field, ok := node.(*ir.DistilledField); ok && field.Spec != nil {
			left[field.Spec]++
		}
	}
	// Each spec that lost a name but not all: its nodes in the original,
	// and the same nodes rebuilt
	type specRun struct{ original, rebuilt []ir.DistilledNode }
	runs := make(map[*ir.DeclSpec]*specRun)
	for i := 0; i < len(original.Children); i++ {
		first, ok := original.Children[i].(*ir.DistilledField)
		if !ok || first.Spec == nil || runs[first.Spec] != nil || left[first.Spec] == 0 || left[first.Spec] == len(first.Spec.Names) {
			continue
		}
		span := first.Location
		// From the spec's doc and the comments in its first value, which
		// are right before its first name (not a group's doc, which is
		// above the group's keyword), to its last name
		start := i
		for start > 0 {
			c, ok := original.Children[start-1].(*ir.DistilledComment)
			if !ok {
				break
			}
			inside := c.Location.StartLine >= span.StartLine && c.Location.EndLine <= span.EndLine
			doc := c.IsDoc() && c.Location.EndLine < span.StartLine &&
				(first.DeclGroup == nil || c.Location.StartLine > first.DeclGroup.StartLine)
			if !inside && !doc {
				break
			}
			start--
		}
		end := i
		for j := i + 1; j < len(original.Children); j++ {
			if field, ok := original.Children[j].(*ir.DistilledField); ok {
				if field.Spec != first.Spec {
					break
				}
				end = j
			}
		}
		run := &specRun{original: original.Children[start : end+1]}
		last := -1 // where the last name left is in rebuilt
		for _, node := range run.original {
			if shown, ok := kept[node.GetLocation()]; ok {
				if _, ok := shown.(*ir.DistilledField); ok {
					last = len(run.rebuilt)
				}
				run.rebuilt = append(run.rebuilt, shown)
			} else if c, ok := node.(*ir.DistilledComment); ok {
				if visited := c.Accept(s); visited != nil {
					run.rebuilt = append(run.rebuilt, visited)
				}
			}
		}
		// The comments of removed names after the last one left go right
		// before it, as the parser puts a spec's comments before its last
		// name: the one at the end of the line, those in their values
		if after := run.rebuilt[last+1:]; len(after) > 0 {
			name := run.rebuilt[last]
			run.rebuilt = append(append(run.rebuilt[:last:last], after...), name)
		}
		runs[first.Spec] = run
		i = end
	}
	if len(runs) == 0 {
		return
	}
	// Each run rebuilt takes the place of what is left of it
	of := make(map[ir.Location]*specRun)
	for _, run := range runs {
		for _, node := range run.original {
			of[node.GetLocation()] = run
		}
	}
	children := make([]ir.DistilledNode, 0, len(stripped.Children))
	done := make(map[*specRun]bool)
	for _, node := range stripped.Children {
		run := of[node.GetLocation()]
		if run == nil {
			children = append(children, node)
		} else if !done[run] {
			done[run] = true
			children = append(children, run.rebuilt...)
		}
	}
	stripped.Children = children
}

// hideSpecNames gives the names left of a const or var spec with several
// names a copy of their Spec without the names the stripper removed, as
// the text prints it (internal/formatter/go_formatter.go#mergeSpecs), so
// that no output format shows a hidden name or its own value. Where the
// places of the names matter, a removed name is _ and the values stay, as
// go doc prints it: in a const, whose values a later spec may repeat, and
// in a var assigned from one call (a, b = f()). From any other var it is
// left out with its own value. stripped is the file after stripping; only
// its copies change.
func hideSpecNames(stripped *ir.DistilledFile) {
	left := make(map[*ir.DeclSpec][]*ir.DistilledField)
	for _, node := range stripped.Children {
		if field, ok := node.(*ir.DistilledField); ok && field.Spec != nil {
			left[field.Spec] = append(left[field.Spec], field)
		}
	}
	for spec, fields := range left {
		if len(fields) == len(spec.Names) {
			continue
		}
		call := len(spec.Values) > 0 && len(spec.Values) != len(spec.Names)
		places := call || slices.Contains(fields[0].Modifiers, ir.ModifierFinal)
		shown := &ir.DeclSpec{}
		if places {
			shown.Values = spec.Values
		}
		// The names left are in order, so each is the next one that matches
		for i, name := range spec.Names {
			switch {
			case len(fields) > 0 && fields[0].Name == name:
				fields = fields[1:]
				if !places && i < len(spec.Values) {
					shown.Values = append(shown.Values, spec.Values[i])
				}
			case places:
				name = "_"
			default:
				continue
			}
			shown.Names = append(shown.Names, name)
		}
		for _, field := range left[spec] {
			field.Spec = shown
		}
	}
}

// keepRepeatedConsts mends the consts left of a group after specs the
// stripper removed, so that none reads as something else:
//   - the first const left that repeats the expressions of a removed spec
//     (a const spec without a type or values: KindC in `KindA Kind = iota;
//     kindB = 7; KindC`) would read as repeating the spec printed before
//     it: it takes the removed spec's type, as go doc gives it (go/doc's
//     filterSpecList), and its values (`KindC = 7`);
//   - iota counts the specs of the source, hidden ones included, so the
//     first const left after removed specs whose value, its own or the one
//     it repeats, uses iota has a value that none of the specs printed
//     before it gives (Third in `First = iota; second; Third` reads as 1
//     but is 2): it is marked IotaCountsHidden, keeping its own value as
//     written (`KB ByteSize = 1 << (10 * iota)` after `_ = iota`) or
//     taking the repeated spec's type instead of its values
//     (`Third // iota counts hidden specs`).
//
// The consts left after it count from it as written. original is the file
// before stripping, stripped after; only the kept copies change.
func keepRepeatedConsts(original, stripped *ir.DistilledFile) {
	kept := make(map[ir.Location]*ir.DistilledField)
	for _, node := range stripped.Children {
		if field, ok := node.(*ir.DistilledField); ok && field.DeclGroup != nil {
			kept[field.Location] = field
		}
	}
	var group *ir.Location
	var repeated []*ir.DistilledField // the spec with values the next specs repeat
	removed := false                  // it is removed, and no spec was left since
	hidden := false                   // a spec was removed since the last const left that uses iota
	for _, spec := range constSpecs(original.Children) {
		first := spec[0]
		if group == nil || *group != *first.DeclGroup {
			group, repeated, removed, hidden = first.DeclGroup, nil, false, false
		}
		var left []*ir.DistilledField
		for _, field := range spec {
			if shown, ok := kept[field.Location]; ok {
				left = append(left, shown)
			}
		}
		own := specValues(spec)
		if len(left) == 0 {
			hidden = true
			if len(own) > 0 {
				repeated, removed = spec, true
			}
			continue
		}
		if len(own) > 0 {
			repeated, removed = spec, false
			if hidden && usesIota(own) {
				hidden = false
				for _, shown := range left {
					shown.IotaCountsHidden = true
				}
			}
			continue
		}
		if repeated == nil {
			continue
		}
		values := specValues(repeated)
		iota := usesIota(values)
		if mend := removed || iota && hidden; !mend {
			continue // it repeats the spec printed before it, values and all
		}
		removed = false
		if iota {
			hidden = false
		}
		var multi *ir.DeclSpec // the copy of the Spec of a multi-name one
		if !iota && first.Spec != nil {
			multi = &ir.DeclSpec{Names: first.Spec.Names, Values: values}
		}
		for k, field := range spec {
			shown, ok := kept[field.Location]
			if !ok {
				continue
			}
			if typ := repeated[0].Type; typ != nil {
				shown.Type = &ir.TypeRef{Name: typ.Name}
			}
			switch {
			case iota:
				shown.IotaCountsHidden = true
			case k < len(values):
				shown.DefaultValue = values[k]
			}
			if multi != nil {
				shown.Spec = multi
			}
		}
	}
}

// constSpecs returns the specs of the consts of groups among nodes, in
// order, each as the fields of its names.
func constSpecs(nodes []ir.DistilledNode) [][]*ir.DistilledField {
	var specs [][]*ir.DistilledField
	for _, node := range nodes {
		field, ok := node.(*ir.DistilledField)
		if !ok || field.DeclGroup == nil || !slices.Contains(field.Modifiers, ir.ModifierFinal) {
			continue
		}
		if n := len(specs); n > 0 && field.Spec != nil && specs[n-1][0].Spec == field.Spec {
			specs[n-1] = append(specs[n-1], field)
		} else {
			specs = append(specs, []*ir.DistilledField{field})
		}
	}
	return specs
}

// specValues returns the values of the spec whose names' fields spec
// holds, as written: none for a const that repeats the spec before it.
func specValues(spec []*ir.DistilledField) []string {
	if spec[0].Spec != nil {
		return spec[0].Spec.Values
	}
	if spec[0].DefaultValue != "" {
		return []string{spec[0].DefaultValue}
	}
	return nil
}

// usesIota reports whether one of the expressions uses the predeclared
// iota: an identifier iota that is not the name selected from a package or
// a value (pkg.iota).
func usesIota(values []string) bool {
	for _, value := range values {
		fset := token.NewFileSet()
		var s scanner.Scanner
		s.Init(fset.AddFile("", fset.Base(), len(value)), []byte(value), nil, 0)
		prev := token.ILLEGAL
		for {
			_, tok, lit := s.Scan()
			if tok == token.EOF {
				break
			}
			if tok == token.IDENT && lit == "iota" && prev != token.PERIOD {
				return true
			}
			prev = tok
		}
	}
	return false
}

// keepGroupDocs puts back the doc of a const or var group whose first spec
// the stripper removed while a later one is left, and the comment after
// "const (" on its line, unless it follows a spec there: the stripper drops
// the comments right above a declaration with it (Stripper.visitChildList),
// but these belong to the whole group. They go before the group's first
// node that is left, when s keeps them (--docstrings, --comments).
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
		// The group's own comments the stripper dropped, among those right
		// before its first field (the parser puts them there, before those
		// of the first spec): the doc comments above the keyword and the
		// comment after it on its line, unless a spec is written between
		// them (`const ( q = 1 // nine`): that comment ends the spec's line,
		// so it is the spec's and goes with it
		start := i
		for start > 0 && original.Children[start-1].GetNodeKind() == ir.KindComment {
			start--
		}
		var docs []ir.DistilledNode
		for _, n := range original.Children[start:i] {
			c := n.(*ir.DistilledComment)
			doc := c.IsDoc() && c.Location.StartLine > 0 && c.Location.EndLine < group.StartLine
			afterSpec := field.Location.StartLine == c.Location.StartLine && field.Location.StartColumn < c.Location.StartColumn
			opening := c.Location.StartLine == group.StartLine && withinGroup(c.Location, group) && !afterSpec
			if (doc || opening) && !present[c.Location] {
				docs = append(docs, c)
			}
		}
		if len(docs) == 0 {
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
		// comment inside it, the one after the keyword on its line included
		at := slices.IndexFunc(stripped.Children, func(n ir.DistilledNode) bool {
			return inGroup(n) || n.GetNodeKind() == ir.KindComment && withinGroup(n.GetLocation(), group)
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

// withinGroup reports whether at starts inside group, after its keyword
// and before its ")", as the text prints it in the group
// (internal/formatter/go_formatter.go#withinGroup).
func withinGroup(at ir.Location, group ir.Location) bool {
	if at.StartLine <= 0 {
		return false
	}
	afterStart := at.StartLine > group.StartLine || at.StartLine == group.StartLine && at.StartColumn > group.StartColumn
	beforeEnd := at.StartLine < group.EndLine || at.StartLine == group.EndLine && at.StartColumn < group.EndColumn
	return afterStart && beforeEnd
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
