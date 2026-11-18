package formatter

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/janreges/ai-distiller/internal/ir"
	"github.com/janreges/ai-distiller/internal/language/esutil"
	"github.com/janreges/ai-distiller/internal/language/javascript"
	"github.com/janreges/ai-distiller/internal/language/typescript"
	"github.com/janreges/ai-distiller/internal/processor"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// distillES runs the real TypeScript or JavaScript processor (by the
// extension of name), with the stripper for opts, and the text formatter
// with the import filter on, as `aid --format text` does, and returns the
// lines between the <file> tags.
func distillES(t *testing.T, name, src string, opts processor.ProcessOptions) []string {
	t.Helper()
	var file *ir.DistilledFile
	var err error
	if ext := filepath.Ext(name); ext == ".js" || ext == ".jsx" {
		file, err = javascript.NewProcessor().ProcessWithOptions(context.Background(), strings.NewReader(src), name, opts)
	} else {
		file, err = typescript.NewProcessor().ProcessWithOptions(context.Background(), strings.NewReader(src), name, opts)
	}
	require.NoError(t, err)
	var b strings.Builder
	require.NoError(t, NewLanguageAwareTextFormatter(Options{ProcessingOptions: ProcessingInfo{FilterImports: true}}).Format(&b, file))
	lines := strings.Split(strings.TrimSuffix(b.String(), "\n"), "\n")
	require.GreaterOrEqual(t, len(lines), 2)
	return lines[1 : len(lines)-1]
}

// esDefault are the default flags: public declarations with their docs, no
// bodies, no other comments.
var esDefault = processor.ProcessOptions{
	IncludeImports: true, IncludeDocstrings: true, IncludeAnnotations: true, IncludeFields: true, IncludeMethods: true,
}

// esAll adds the private, protected and internal declarations.
var esAll = processor.ProcessOptions{
	IncludeImports: true, IncludeDocstrings: true, IncludeAnnotations: true, IncludeFields: true, IncludeMethods: true,
	IncludePrivate: true, IncludeProtected: true,
}

// esImpl adds the bodies.
var esImpl = processor.ProcessOptions{
	IncludeImports: true, IncludeDocstrings: true, IncludeAnnotations: true, IncludeFields: true, IncludeMethods: true,
	IncludeImplementation: true,
}

// The import filter keeps an import whose name the printed text uses: a name
// with `$` in it, a use on any line outside the imports (also below an
// import-looking line in a namespace, a `declare module` or a body), and a
// use in the entity of an import alias.
func TestESImportFilterKeepsUsedImports(t *testing.T) {
	cases := []struct {
		name, file, src string
		opts            processor.ProcessOptions
		kept, removed   []string
	}{
		{
			name: "names with $",
			file: "dollar.ts",
			src: "import type { $ZodType } from './schemas';\nimport { obs$ } from './rx';\nimport { obs } from './plain';\n" +
				"export function f(x: $ZodType): typeof obs$ { return obs$; }\n",
			opts:    esDefault,
			kept:    []string{"import type { $ZodType } from './schemas'", "import { obs$ } from './rx'"},
			removed: []string{"import { obs } from './plain'"},
		},
		{
			name:    "a lone $ in JavaScript",
			file:    "dollar.js",
			src:     "import $ from 'jquery';\nexport const el = $('#x');\n",
			opts:    esDefault,
			kept:    []string{"import $ from 'jquery'"},
			removed: nil,
		},
		{
			name: "an import alias in a namespace below the use",
			file: "f1.ts",
			src: "import { Alpha } from './alpha';\nimport { Beta } from './beta';\nimport { Gone } from './gone';\n\n" +
				"export function useAlpha(a: Alpha): Beta {\n  return null as any;\n}\n\n" +
				"export namespace Shapes {\n  import Polygon = Geometry.Polygon;\n  export const area = (p: Polygon): number => 0;\n}\n",
			opts:    esDefault,
			kept:    []string{"import { Alpha } from './alpha'", "import { Beta } from './beta'", "    import Polygon = Geometry.Polygon"},
			removed: []string{"import { Gone } from './gone'"},
		},
		{
			name: "an import in a declare module below the use",
			file: "f2.ts",
			src: "import { Alpha } from './alpha';\nimport Beta from './beta';\n\n" +
				"export function useAlpha(a: Alpha): Beta {\n  return null as any;\n}\n\n" +
				"declare module 'ext' {\n  import { Gamma } from './gamma';\n  export function g(x: Gamma): void;\n}\n",
			opts: esDefault,
			kept: []string{"import { Alpha } from './alpha'", "import Beta from './beta'", "    import { Gamma } from './gamma'"},
		},
		{
			name:    "a use between two imports",
			file:    "between.ts",
			src:     "import { execa } from 'execa';\nconst $ = execa({});\nimport * as gen from './gen';\n\nexport function run(): void {}\n",
			opts:    esAll,
			kept:    []string{"import { execa } from 'execa'"},
			removed: []string{"import * as gen from './gen'"},
		},
		{
			name: "a require in a printed body below the use",
			file: "f3.ts",
			src: "import { Alpha } from './alpha';\n\nexport function useAlpha(a: Alpha): void {}\n\n" +
				"export class Loader {\n  load(): void {\n    const fs = require('fs');\n    fs.readFileSync('x');\n  }\n}\n",
			opts: esImpl,
			kept: []string{"import { Alpha } from './alpha'", "        const fs = require('fs');"},
		},
		{
			name: "a require in a printed JavaScript body below the use",
			file: "f6.js",
			src: "import { Alpha } from './alpha';\n\n/** @param {Alpha} a */\nexport function useAlpha(a) {}\n\n" +
				"export class Loader {\n  load() {\n    const fs = require('fs');\n    fs.readFileSync('x');\n  }\n}\n",
			opts: esImpl,
			kept: []string{"import { Alpha } from './alpha'"},
		},
		{
			name: "the namespace an import alias names",
			file: "f4.ts",
			src: "import * as Geometry from './geometry';\nimport * as Unused from './unused';\nimport Polygon = Geometry.Polygon;\n\n" +
				"export function area(p: Polygon): number {\n  return 0;\n}\n",
			opts:    esDefault,
			kept:    []string{"import * as Geometry from './geometry'", "import Polygon = Geometry.Polygon"},
			removed: []string{"import * as Unused from './unused'"},
		},
		{
			// The alias goes, so nothing uses its namespace either.
			name:    "the namespace of an unused alias",
			file:    "f4b.ts",
			src:     "import * as Geometry from './geometry';\nimport Polygon = Geometry.Polygon;\n\nexport function area(): number {\n  return 0;\n}\n",
			opts:    esDefault,
			removed: []string{"import * as Geometry from './geometry'", "import Polygon = Geometry.Polygon"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lines := distillES(t, tc.file, tc.src, tc.opts)
			for _, want := range tc.kept {
				assert.Contains(t, lines, want)
			}
			for _, gone := range tc.removed {
				assert.NotContains(t, lines, gone)
			}
		})
	}
}

// `export import fs = require('fs')` prints as written, with module fs.
func TestESExportImportRequire(t *testing.T) {
	src := "export import fs = require('fs');\nimport path = require('path');\nexport function f(p: typeof path): void {}\n"
	assert.Equal(t, []string{"export import fs = require('fs')", "import path = require('path')", "export function f(p: typeof path): void"},
		distillES(t, "req.ts", src, esDefault))
}

// A JSDoc `{` that never closes leaves its own tag untyped, not the tags
// after it.
func TestESJSDocUnclosedBrace(t *testing.T) {
	src := "/**\n * @param {Object a - broken\n * @param {string} b\n * @returns {number}\n */\nexport function f(a, b) {}\n"
	lines := distillES(t, "jsdoc_open.js", src, esDefault)
	assert.Equal(t, "export function f(a, b: string) -> number", lines[len(lines)-1])
}

// `export =` and `export default` with a value that holds no function and
// does not fit the cap, as written or joined, print an object literal's
// shape or a placeholder of its kind, so the reader sees that the export
// exists; --implementation=1 prints the value whole.
func TestESExportValuePlaceholder(t *testing.T) {
	long := "{\n  alpha: 'aaaaaaaaaaaaaaaaaaaa',\n  beta: 'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb',\n" +
		"  gamma: 'cccccccccccccccccccccccccc',\n  delta: [1, 2, 3, 4, 5, 6, 7, 8, 9, 10],\n};\n"
	for _, stmt := range []string{"export =", "export default"} {
		assert.Equal(t, []string{"export interface Keep {", "}",
			stmt + " { alpha: 'aaaaaaaaaaaaaaaaaaaa', beta: ..., gamma: 'cccccccccccccccccccccccccc', delta: [...] }"},
			distillES(t, "expeq.ts", "export interface Keep {}\n"+stmt+" "+long, esDefault), stmt)
		assert.Equal(t, []string{"export interface Keep {", "}", stmt + " {",
			"    alpha: 'aaaaaaaaaaaaaaaaaaaa',",
			"    beta: 'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb',",
			"    gamma: 'cccccccccccccccccccccccccc',",
			"    delta: [1, 2, 3, 4, 5, 6, 7, 8, 9, 10],",
			"}"},
			distillES(t, "expeq.ts", "export interface Keep {}\n"+stmt+" "+long, esImpl), stmt)
	}
	assert.Equal(t, []string{"export interface Keep {", "}", "export = { a: 1 }"},
		distillES(t, "expeq.ts", "export interface Keep {}\nexport = { a: 1 };\n", esDefault))
	assert.Equal(t, []string{"export default defineConfig({ plugins: [react()] })"},
		distillES(t, "vite.config.js", "export default defineConfig({\n  plugins: [react()],\n});\n", esDefault))
	assert.Equal(t, []string{"export default defineConfig(...)"},
		distillES(t, "vite.config.js", "export default defineConfig({\n  plugins: [react(), tsconfigPaths(), svgr({ exportAsDefault: true })],\n});\n", esDefault))
	// The function of `export default` keeps its body with
	// --implementation=1, as a declared function does.
	assert.Equal(t, []string{"export default memo(function List(props) {...})"},
		distillES(t, "list.js", "export default memo(function List(props) {\n  return props.a;\n});\n", esDefault))
	assert.Equal(t, []string{"export default memo(function List(props) {", "    return props.a;", "})"},
		distillES(t, "list.js", "export default memo(function List(props) {\n  return props.a;\n});\n", esImpl))
}

// In a constant initialised with a call that takes a function, an object
// literal argument over the value cap prints as {...}; the function keeps
// its signature, and a call that takes no function is left as it is.
func TestESLongObjectArgumentInWrapperCall(t *testing.T) {
	methods := "{\n  check(...chks) { return 1; },\n  with(...chks) { return 2; },\n  clone(def, params) { return 3; },\n" +
		"  brand() { return 4; },\n  register(reg, meta) { return 5; },\n}"
	ts := "export const ZodType: Ctor<ZodType> = core.$constructor<ZodType>(\"ZodType\", (inst, def) => {\n  init(inst);\n}, " + methods + ");\n" +
		"export const small = core.$constructor(\"S\", (inst) => {}, { a() {} });\n"
	assert.Equal(t, []string{
		`export const ZodType: Ctor<ZodType> = core.$constructor<ZodType>("ZodType", (inst, def) => {...}, {...})`,
		`export const small = core.$constructor("S", (inst) => {}, { a() })`,
	}, distillES(t, "schemas.ts", ts, esDefault))

	js := "export const ZodType = core.$constructor(\"ZodType\", (inst, def) => {\n  init(inst);\n}, " + methods + ");\n"
	assert.Equal(t, []string{`export const ZodType = core.$constructor("ZodType", (inst, def) => {...}, {...})`},
		distillES(t, "schemas.js", js, esDefault))
}

// A string or template literal that spans lines keeps each declaration on
// one line: in a signature it reads as its quotes around three dots, and as
// an `export default` value it is a placeholder. --implementation=1 prints
// it as written, its lines unmoved.
func TestESMultiLineLiteralKeepsOneLine(t *testing.T) {
	ts := "export function e(t = `multi\nline`): void {}\nexport default `\n<b>x</b>\n`;\n"
	assert.Equal(t, []string{"export function e(t = `...`): void", "export default ..."}, distillES(t, "tmpl.ts", ts, esDefault))

	js := "export const C = styled(Base)((p) => p.a, `\n  color: red;\n`);\nexport default `\nx\n`;\n"
	assert.Equal(t, []string{"export const C = styled(Base)((p) => p.a, `...`)", "export default ..."}, distillES(t, "tmpl.js", js, esDefault))

	tmpl := "export const Q = `\nquery {\n  user\n}\n`;\nexport default `\n<b>x</b>\n`;\n"
	for _, name := range []string{"q.ts", "q.js"} {
		assert.Equal(t, []string{"export const Q = `", "query {", "  user", "}", "`", "export default `", "<b>x</b>", "`"},
			distillES(t, name, tmpl, esImpl), name)
	}
}

// --expand NAME keeps the body of a getter, setter or generator called NAME.
func TestESExpandMatchesAccessorsAndGenerators(t *testing.T) {
	expand := func(patterns ...string) processor.ProcessOptions {
		opts := esDefault
		opts.ExpandSymbols = patterns
		return opts
	}
	ts := "export class Box {\n  get size(): number { return 1; }\n  set size(v: number) { this.v = v; }\n" +
		"  *items(): Generator<number> { yield 1; }\n  load(): void { console.log(1); }\n}\n" +
		"export function* gen(): Generator<number> { yield 2; }\n"
	assert.Equal(t, []string{"export class Box {",
		"    public get size(): number { return 1; }",
		"    public set size(v: number) { this.v = v; }",
		"    public *items(): Generator<number> { yield 1; }",
		"    public load(): void",
		"}",
		"export function* gen(): Generator<number> { yield 2; }"},
		distillES(t, "acc.ts", ts, expand("size", "items", "gen")))

	js := "export class Box {\n  get size() { return 1; }\n  *items() { yield 1; }\n}\nexport function* gen() { yield 2; }\n"
	assert.Equal(t, []string{"export class Box {",
		"    get size() { return 1; }",
		"    *items() { yield 1; }",
		"}",
		"export function* gen() { yield 2; }"},
		distillES(t, "acc.js", js, expand("size", "items", "gen")))
}

// A method, accessor or interface member with a quoted, computed or numeric
// name prints it as written, on one line, once (TypeScript printed an empty
// name, `public ()`, `property : string`; JavaScript `[[Symbol.iterator]]()`);
// --expand finds it by the text inside its brackets or quotes, visibility
// applies, and the structured formats carry the name.
func TestESMemberNamesAsWritten(t *testing.T) {
	cls := "export class A {\n  [Symbol.iterator]() { return it(); }\n  [\n    Symbol.asyncIterator\n  ]() {}\n  get [k]() { return 1; }\n" +
		"  'quoted-key'() { return q(); }\n  7() {}\n  static [s]() {}\n}\n"
	js := []string{"export class A {", "    [Symbol.iterator]()", "    [Symbol.asyncIterator]()", "    get [k]()",
		"    'quoted-key'()", "    7()", "    static [s]()", "}"}
	assert.Equal(t, js, distillES(t, "nm.js", cls, esDefault))
	ts := []string{"export class A {", "    public [Symbol.iterator]()", "    public [Symbol.asyncIterator]()", "    public get [k]()",
		"    public 'quoted-key'()", "    public 7()", "    public static [s]()", "}"}
	assert.Equal(t, ts, distillES(t, "nm.ts", cls, esDefault))

	expand := esDefault
	expand.ExpandSymbols = []string{"Symbol.iterator", "quoted-key"}
	js[1], js[4] = "    [Symbol.iterator]() { return it(); }", "    'quoted-key'() { return q(); }"
	assert.Equal(t, js, distillES(t, "nm.js", cls, expand))
	ts[1], ts[4] = "    public [Symbol.iterator]() { return it(); }", "    public 'quoted-key'() { return q(); }"
	assert.Equal(t, ts, distillES(t, "nm.ts", cls, expand))

	intf := "export interface I {\n  'quoted-key': string;\n  123: boolean;\n  [Symbol.iterator](): Iterator<number>;\n  42(): void;\n}\n" +
		"export abstract class B {\n  private [p]() {}\n  protected abstract 'q'(): void;\n  abstract [k](): void;\n}\n"
	assert.Equal(t, []string{"export interface I {", "    property 'quoted-key': string", "    property 123: boolean",
		"    method [Symbol.iterator](): Iterator<number>", "    method 42(): void", "}", "",
		"export abstract class B {", "    public abstract [k](): void", "}"}, distillES(t, "iq.ts", intf, esDefault))
	assert.Equal(t, []string{"export interface I {", "    property 'quoted-key': string", "    property 123: boolean",
		"    method [Symbol.iterator](): Iterator<number>", "    method 42(): void", "}", "",
		"export abstract class B {", "    private [p]()", "    protected abstract 'q'(): void", "    public abstract [k](): void", "}"},
		distillES(t, "iq.ts", intf, esAll))

	file, err := typescript.NewProcessor().ProcessWithOptions(context.Background(), strings.NewReader(intf), "iq.ts", esDefault)
	require.NoError(t, err)
	out := structuredOutputs(t, file)
	assert.Contains(t, out["jsonl"], `"name":"[Symbol.iterator]"`)
	assert.Contains(t, out["jsonl"], `"name":"'quoted-key'"`)
	assert.Contains(t, out["json-structured"], `"name": "123"`)
	assert.Contains(t, out["xml"], `name="[Symbol.iterator]"`)
}

// A TypeScript constant whose initialiser does not fit the value cap, as
// written or joined, keeps a placeholder of its kind ({...}, [...], ...)
// instead of a bare name; one that spans lines only by layout and fits once
// joined prints joined; --implementation=1 prints the initialiser whole.
func TestESLongConstInitialiserElided(t *testing.T) {
	long := strings.Repeat("y", 80)
	ts := "export const P = {\n  a: (x: number) => x,\n};\n" +
		"export const H = [\n  http.get('/a', handler),\n];\n" +
		"export const R = {\n  a: 1,\n} as const;\n" +
		"export const S = 'ssssssssssssssssssssssssssssssssssssssssssssssssssssssssssssssssssssssssssssssssssss';\n" +
		"export const Q = [1, 2];\n" +
		"export const LP = {\n  a: (x: number) => " + long + ",\n};\n" +
		"export const LH = [\n  http.get('/a', " + long + "),\n];\n" +
		"export const LR = {\n  a: " + long + ",\n} as const;\n"
	assert.Equal(t, []string{
		"export const P = { a: (x: number) => x }",
		"export const H = [http.get('/a', handler)]",
		"export const R = { a: 1 } as const",
		"export const S = ...",
		"export const Q = [1, 2]",
		"export const LP = { a: (x: number) => ... }",
		"export const LH = [...]",
		"export const LR = { a: ... } as const",
	}, distillES(t, "consts.ts", ts, esDefault))
	assert.Equal(t, []string{
		"export const P = {",
		"    a: (x: number) => x,",
		"}",
	}, distillES(t, "consts.ts", "export const P = {\n  a: (x: number) => x,\n};\n", esImpl))
}

// TypeScript and JavaScript constants follow one rule: a value that is short
// and on one line prints as written; one that spans lines only by layout
// prints joined when that fits the cap; an object literal with a named
// member prints its shape; anything else prints a placeholder of its kind (a
// call keeps its callee, `new` its class); --implementation=1
// prints the whole initializer. A comment or a multi-line literal is not
// layout. A JavaScript object literal no longer prints its keys alone
// (`{ a, b }` reads as shorthand).
func TestESConstantValuePlaceholders(t *testing.T) {
	src := "export const P1 = { a: 1 };\n" +
		"export const P2 = { a: 1, b: 'x' };\n" +
		"export const api = {\n  get(url) { return url; },\n  post: (url, body) => body,\n};\n" +
		"export const routes = {\n  home: { path: '/', title: 'Home' },\n  about: { path: '/about', title: 'About us' },\n};\n" +
		"export let list = [\n  1,\n  2,\n];\n" +
		"export const store = configureStore({\n  reducer: { auth, posts, comments, users, settings, notifications },\n  devTools: true,\n});\n" +
		"export const schema = z\n  .object({ name: z.string() })\n  .strict();\n" +
		"export const cache = new Map([\n  ['alpha', 1],\n  ['beta', 2],\n  ['gamma', 3],\n  ['delta', 4],\n  ['epsilon', 5],\n  ['zeta', 6],\n]);\n" +
		"export const Box = styled.div`\n  color: red;\n`;\n" +
		"export var sum = 1 +\n  2;\n" +
		"export const noted = {\n  a: 1, // first\n};\n"
	want := []string{
		"export const P1 = { a: 1 }",
		"export const P2 = { a: 1, b: 'x' }",
		"export const api = { get(url) { return url; }, post: (url, body) => body }",
		"export const routes = { home: {...}, about: {...} }",
		"export let list = [1, 2]",
		"export const store = configureStore(...)",
		"export const schema = z.object({ name: z.string() }).strict()",
		"export const cache = new Map(...)",
		"export const Box = styled.div`...`",
		"export var sum = 1 + 2",
		"export const noted = { a: 1 }",
	}
	for _, name := range []string{"consts.ts", "consts.js"} {
		assert.Equal(t, want, distillES(t, name, src, esDefault), name)
		impl := distillES(t, name, src, esImpl)
		assert.Contains(t, impl, "export const api = {", name)
		assert.Contains(t, impl, "    get(url) { return url; },", name)
		assert.Contains(t, impl, "export const store = configureStore({", name)
		assert.Contains(t, impl, "export var sum = 1 +", name)
		assert.Contains(t, impl, "    a: 1, // first", name)
		assert.NotContains(t, impl, "export const routes = { home: {...}, about: {...} }", name)
	}
}

// A class field follows the rule of a constant: a function prints its
// signature, its body read {...}, any other value as written, joined or as a
// placeholder; --implementation=1 prints the whole initializer indented
// under the field, its last line closing at the field's indentation.
func TestESClassFieldValues(t *testing.T) {
	long := strings.Repeat("z", 90)
	body := "  static cfg = {\n    a: 1,\n    b: 2,\n  };\n  list = [\n    '" + long + "',\n    2,\n  ];\n" +
		"  h = (e) => {\n    return e;\n  };\n  d = debounce((e) => {\n    go(e);\n  }, 300);\n  short = { a: 1 };\n"
	src := "export class A {\n" + body + "}\n"
	for name, prefix := range map[string]string{"fields.ts": "public ", "fields.js": ""} {
		assert.Equal(t, []string{"export class A {",
			"    " + prefix + "static cfg = { a: 1, b: 2 }",
			"    " + prefix + "list = [...]",
			"    " + prefix + "h = (e) => {...}",
			"    " + prefix + "d = debounce((e) => {...}, 300)",
			"    " + prefix + "short = { a: 1 }",
			"}"}, distillES(t, name, src, esDefault), name)
		assert.Equal(t, []string{"export class A {",
			"    " + prefix + "static cfg = {",
			"        a: 1,",
			"        b: 2,",
			"    }",
			"    " + prefix + "list = [",
			"        '" + long + "',",
			"        2,",
			"    ]",
			"    " + prefix + "h = (e) => {",
			"        return e;",
			"    }",
			"    " + prefix + "d = debounce((e) => {",
			"        go(e);",
			"    }, 300)",
			"    " + prefix + "short = { a: 1 }",
			"}"}, distillES(t, name, src, esImpl), name)
	}
	// A chain's last line closes a line of the chain, not the first line:
	// it stays indented with the chain.
	chain := "export class B {\n  schema = z\n    .object({ a: z.string() })\n    .and(\n      z.object({ b: z.number(), c: z.boolean(), d: z.string().min(1, 'Required') }),\n    );\n}\n"
	assert.Equal(t, []string{"export class B {",
		"    public schema = z",
		"        .object({ a: z.string() })",
		"        .and(",
		"          z.object({ b: z.number(), c: z.boolean(), d: z.string().min(1, 'Required') }),",
		"        )",
		"}"}, distillES(t, "chain.ts", chain, esImpl))
	assert.Equal(t, []string{"export class B {", "    public schema = z.object(...).and(...)", "}"},
		distillES(t, "chain.ts", chain, esDefault))
}

// A namespace keeps `export` and `declare` as written, and `declare global`
// prints as a block with its members.
func TestESNamespaceKeywordsAndDeclareGlobal(t *testing.T) {
	src := "export namespace NS {\n  export const a = 1;\n}\nexport declare namespace D {\n  const z: number;\n}\n" +
		"declare global {\n  interface Window { app: App }\n  var __DEV__: boolean;\n}\nexport {};\n"
	assert.Equal(t, []string{
		"export namespace NS {",
		"    export const a = 1",
		"}",
		"export declare namespace D {",
		"    const z: number",
		"}",
		"declare global {",
		"    interface Window {",
		"        property app: App",
		"    }",
		"    var __DEV__: boolean",
		"}",
	}, distillES(t, "global.d.ts", src, esDefault))
}

// A function or class body that spans lines is never joined: only a line
// break separates its statements, and by ASI `return` before a line break
// returns nothing. The body is left out as in a signature, a class body
// reads {...}; a body written on one line stays.
func TestESJoinedValueKeepsStatementBoundaries(t *testing.T) {
	src := "export default {\n  name: 'counter',\n  methods: {\n    inc() {\n      this.count++\n      this.save()\n    },\n  },\n}\n\n" +
		"export const Klass = class {\n  a = 1\n  b = 2\n}\n\n" +
		"export const getter = {\n  get value() {\n    return\n      this.v\n  },\n}\n" +
		"export const short = {\n  get value() { return this.v },\n}\n"
	for _, name := range []string{"asi.js", "asi.ts"} {
		assert.Equal(t, []string{
			"export default { name: 'counter', methods: { inc() } }",
			"export const Klass = class {...}",
			"export const getter = { get value() }",
			"export const short = { get value() { return this.v } }",
		}, distillES(t, name, src, esDefault), name)
	}
}

// The 80 cap counts characters, not bytes: a 60-character Czech string of
// 81 bytes prints as written, not as "...".
func TestESValueCapCountsCharacters(t *testing.T) {
	src := "export const msg = \"Příliš žluťoučký kůň úpěl ďábelské ódy, říká se v češtině.\";\n"
	for _, name := range []string{"u.js", "u.ts"} {
		assert.Equal(t, []string{
			"export const msg = \"Příliš žluťoučký kůň úpěl ďábelské ódy, říká se v češtině.\"",
		}, distillES(t, name, src, esDefault), name)
	}
}

// A class field's name prints as written (the reviewer's input; esAll keeps
// the class that is not exported, as --internal=1 does), and a decorator is
// not its initializer.
func TestESClassFieldNameAsWritten(t *testing.T) {
	src := "class Q {\n  'quoted-key' = 4;\n  [computed] = 5;\n  123 = 6;\n  @observable obs = 3;\n}\n"
	assert.Equal(t, []string{"class Q {", "    'quoted-key' = 4", "    [computed] = 5", "    123 = 6", "    obs = 3", "}"},
		distillES(t, "f3.js", src, esAll))
	assert.Equal(t, []string{"class Q {", "    public 'quoted-key' = 4", "    public [computed] = 5", "    public 123 = 6", "    public obs = 3", "}"},
		distillES(t, "f3.ts", src, esAll))

	// A computed name written over lines joins on one line (review L2).
	over := "export class K {\n  [\n    Symbol.for(\"very.long.key\")\n  ] = 9;\n  static [\n    k\n  ] = 1;\n}\n"
	assert.Equal(t, []string{"export class K {", "    [Symbol.for(\"very.long.key\")] = 9", "    static [k] = 1", "}"},
		distillES(t, "cn.js", over, esDefault))
	assert.Equal(t, []string{"export class K {", "    public [Symbol.for(\"very.long.key\")] = 9", "    public static [k] = 1", "}"},
		distillES(t, "cn.ts", over, esDefault))
}

// The import filter takes for imports only the lines the formatter printed
// as imports (and a `require(...)` variable): a line of a template literal
// that looks like an import stays, with --implementation=1, in a value or a
// body. In a namespace the content of a template literal prints unchanged,
// its blank lines too, while the namespace indents its members.
func TestESTemplateContentIsNotAnImport(t *testing.T) {
	tpl := "export const snippet = `\nimport { z } from \"zod\";\nimport React from 'react'\nconst schema = z.string();\n`;\n" +
		"export function f() {\n  return 1;\n}\n"
	assert.Equal(t, []string{
		"export const snippet = `",
		"import { z } from \"zod\";",
		"import React from 'react'",
		"const schema = z.string();",
		"`",
		"export function f() {",
		"    return 1;",
		"}",
	}, distillES(t, "tpl.ts", tpl, esImpl))
	tpl2 := "export function g() {\n  return `\nimport React from 'react'\nconst x = 1;\n`;\n}\n"
	assert.Equal(t, []string{
		"export function g() {",
		"    return `",
		"import React from 'react'",
		"const x = 1;",
		"`;",
		"}",
	}, distillES(t, "tpl2.ts", tpl2, esImpl))

	ns := "import { unused } from 'u';\nconst fs = require('fs');\nexport namespace N {\n" +
		"  export const snippet = `\nimport { z } from \"zod\";\n\nimport React from 'react'\n    indented\n`;\n" +
		"  export function g() {\n    const a = 1;\n\n    return `\nimport React from 'react'\n\nconst x = 1;\n`;\n  }\n" +
		"  export namespace M {\n    import G = ns.H;\n    export const t = `\nimport X from 'x'\n`;\n  }\n}\n"
	assert.Equal(t, []string{
		"export namespace N {",
		"    export const snippet = `",
		"import { z } from \"zod\";",
		"",
		"import React from 'react'",
		"    indented",
		"`",
		"    export function g() {",
		"        const a = 1;",
		"",
		"        return `",
		"import React from 'react'",
		"",
		"const x = 1;",
		"`;",
		"    }",
		"    export namespace M {",
		"        export const t = `",
		"import X from 'x'",
		"`",
		"    }",
		"}",
	}, distillES(t, "ns.ts", ns, esImpl))
	// Unused imports still go: at the top, a `require(...)` variable, and in
	// a namespace (above).
	req := "const fs = require('fs');\nconst { join } = require('path');\nexport function f(a) { return join(a); }\n"
	assert.Equal(t, []string{
		"const { join } = require('path')",
		"export function f(a) { return join(a); }",
	}, distillES(t, "req.js", req, esImpl))
}

// In a joined value a function keeps its arrow or keyword when its body is
// left out, the body read {...} (an expression body ...): `() => {...}`,
// not `()`, which reads as a value. An arrow function whose body is an
// expression joins whole over several lines: it has no statements, and the
// import its body uses stays.
func TestESJoinedFunctionValuesKeepTheirArrow(t *testing.T) {
	src := "import { BrowserRouter as Router } from 'react-router'\n" +
		"export const handlers = {\n  onClick: () => {\n    doIt()\n    log()\n  },\n  onKey: (e) => e.key,\n" +
		"  render: (Story) => (\n    <Router>\n      <Story />\n    </Router>\n  ),\n}\n" +
		"export const iife = (() => {\n  const x = 1\n  return x\n})()\n" +
		"export const iife2 = (async () => {\n  await go()\n})()\n" +
		"export const fe = [function () {\n  a()\n  b()\n}]\n" +
		"export const decorators = [\n  (Story) => (\n    <Router>\n      <Story />\n    </Router>\n  ),\n]\n"
	for _, name := range []string{"fns.jsx", "fns.tsx"} {
		assert.Equal(t, []string{
			"import { BrowserRouter as Router } from 'react-router'",
			"export const handlers = { onClick: () => {...}, onKey: (e) => e.key, render: (Story) => ... }",
			"export const iife = (() => {...})()",
			"export const iife2 = (async () => {...})()",
			"export const fe = [function () {...}]",
			"export const decorators = [(Story) => (<Router><Story /></Router>)]",
		}, distillES(t, name, src, esDefault), name)
	}
}

// The signature form follows the same rule (the coordinator's input plus
// more): a class field that holds a function and a call that takes one keep
// the function's arrow or keyword, its body in braces read {...} ({} when it
// is empty), an expression body joined while it fits, else ... Nothing reads
// as a parenthesised value.
func TestESSignatureFunctionValuesKeepTheirArrow(t *testing.T) {
	long := "compute(" + strings.Repeat("a", 80) + ")"
	src := "export class Timer {\n  onExpire = (reason) => {\n    console.log(reason)\n  }\n" +
		"  onKey = (e) =>\n    e.key\n  onLong = (e) => " + long + "\n" +
		"  onFn = function (x) {\n    return x\n  }\n}\n" +
		"export const onScroll = debounce((e) => {\n  update(e)\n}, 300)\n" +
		"export const Input = forwardRef((props, ref) => {\n  return <input ref={ref} {...props} />\n})\n" +
		"export const p = new Promise((resolve) => {\n  setTimeout(resolve, 1)\n})\n" +
		"export const noop = make(() => {})\n"
	for name, prefix := range map[string]string{"sig.js": "", "sig.tsx": "public "} {
		assert.Equal(t, []string{
			"export class Timer {",
			"    " + prefix + "onExpire = (reason) => {...}",
			"    " + prefix + "onKey = (e) => e.key",
			"    " + prefix + "onLong = (e) => ...",
			"    " + prefix + "onFn = function (x) {...}",
			"}",
			"export const onScroll = debounce((e) => {...}, 300)",
			"export const Input = forwardRef((props, ref) => {...})",
			"export const p = new Promise((resolve) => {...})",
			"export const noop = make(() => {})",
		}, distillES(t, name, src, esDefault), name)
	}
}

// A destructuring declaration prints its pattern as written, on one line
// (TypeScript printed an empty name: `export const  = configureAuth(...)`).
// The import filter reads the pattern: an import used only in its default
// value stays while the declaration prints. In TypeScript one that is not
// exported is internal, unless an export list names a name it binds; the
// structured formats name it by its pattern.
func TestESDestructuringDeclaration(t *testing.T) {
	src := "import { configureAuth } from 'react-query-auth'\nimport { DEF } from './d'\n" +
		"export const { useUser, useLogin } = configureAuth(authConfig)\n" +
		"export const [a, b] = pair()\n" +
		"const {\n  x,\n  y: renamed = DEF,\n} = obj\n" +
		"const { q } = obj2\nexport { q }\n"
	all := []string{
		"import { configureAuth } from 'react-query-auth'",
		"import { DEF } from './d'",
		"export const { useUser, useLogin } = configureAuth(authConfig)",
		"export const [a, b] = pair()",
		"const { x, y: renamed = DEF } = obj",
		"const { q } = obj2",
		"export { q }",
	}
	assert.Equal(t, all, distillES(t, "d.js", src, esDefault))
	assert.Equal(t, all, distillES(t, "d.ts", src, esAll))
	assert.Equal(t, []string{all[0], all[2], all[3], all[5], all[6]}, distillES(t, "d.ts", src, esDefault))

	file, err := typescript.NewProcessor().ProcessWithOptions(context.Background(), strings.NewReader(src), "d.ts", esDefault)
	require.NoError(t, err)
	out := structuredOutputs(t, file)
	assert.Contains(t, out["jsonl"], `"name":"{ useUser, useLogin }"`)
	assert.Contains(t, out["json-structured"], `"name": "[a, b]"`)
	assert.Contains(t, out["xml"], `<field name="{ q }" visibility="public" modifiers="final" default="obj2"/>`)
}

// An object literal over the cap keeps its member list (R1: the tester's
// repro from react-redux-realworld's agent.js and bulletproof-react's api
// and paths printed {...}): each member with its value left out by kind, a
// function with its signature, a nested object as {...}, a short scalar as
// written (bulletproof-react's metadata, zod's schemaType); `as const`
// stays; a huge literal stops at MaxShapeLen with a final `...`. It is the
// same in a class field and `export default`, --implementation=1 prints the
// whole value, and the structured formats carry the shape.
func TestESObjectShape(t *testing.T) {
	src := "const requests = {\n" +
		"  del: url =>\n    superagent.del(`${API_ROOT}${url}`).use(tokenPlugin).then(responseBody),\n" +
		"  put: (url, body) =>\n    superagent.put(`${API_ROOT}${url}`, body).use(tokenPlugin).then(responseBody),\n" +
		"};\n" +
		"export const api = {\n  get(url, options) {\n    return fetchApi(url, { ...options, method: 'GET' });\n  },\n" +
		"  post(url, body, options) {\n    return fetchApi(url, { ...options, method: 'POST', body });\n  },\n};\n" +
		"export const paths = {\n  home: {\n    path: '/',\n    getHref: () => '/',\n  },\n" +
		"  auth: {\n    login: { path: '/auth/login', getHref: (to) => `/auth/login?to=${to}` },\n  },\n}%s;\n" +
		"export class Store {\n  static routes = {\n    home: { path: '/', title: 'Home' },\n    about: { path: '/about', title: 'About us' },\n  };\n}\n" +
		"export default {\n  name: 'app',\n  routes: [{ path: '/', component: Home }, { path: '/about', component: About }],\n};\n"
	want := []string{
		"const requests = { del: url => ..., put: (url, body) => ... }",
		"export const api = { get(url, options), post(url, body, options) }",
		"export const paths = { home: {...}, auth: {...} }%s",
		"",
		"export class Store {",
		"    %sstatic routes = { home: {...}, about: {...} }",
		"}",
		"export default { name: 'app', routes: [...] }",
	}
	for name, prefix := range map[string]string{"shape.js": "", "shape.ts": "public "} {
		wrapper := "" // `as const` is TypeScript
		if name == "shape.ts" {
			wrapper = " as const"
		}
		w := append([]string{}, want...)
		w[2] = fmt.Sprintf(w[2], wrapper)
		w[5] = fmt.Sprintf(w[5], prefix)
		code := fmt.Sprintf(src, wrapper)
		assert.Equal(t, w, distillES(t, name, code, esAll), name)
		impl := distillES(t, name, code, esImpl)
		assert.Contains(t, impl, "export const api = {", name)
		assert.Contains(t, impl, "    get(url, options) {", name)
		assert.Contains(t, impl, "}"+wrapper, name)
	}

	var b strings.Builder
	b.WriteString("export const dict = {\n")
	for i := 0; i < 500; i++ {
		fmt.Fprintf(&b, "  key%03d: %d,\n", i, i)
	}
	b.WriteString("};\n")
	for _, name := range []string{"dict.js", "dict.ts"} {
		lines := distillES(t, name, b.String(), esDefault)
		require.Len(t, lines, 1)
		assert.True(t, strings.HasPrefix(lines[0], "export const dict = { key000: 0, key001: 1, "), name)
		assert.True(t, strings.HasSuffix(lines[0], ", ... }"), name)
		assert.LessOrEqual(t, utf8.RuneCountInString(lines[0]), len("export const dict = ")+esutil.MaxShapeLen, name)
	}

	file, err := typescript.NewProcessor().ProcessWithOptions(context.Background(), strings.NewReader(fmt.Sprintf(src, " as const")), "shape.ts", esDefault)
	require.NoError(t, err)
	out := structuredOutputs(t, file)
	assert.Contains(t, out["jsonl"], `"default":"{ get(url, options), post(url, body, options) }"`)

	// A short scalar: a string, a template literal without a substitution, a
	// number, true, false, null, undefined, a name or a plain member chain,
	// also with `as T`, at most 30 characters on one line.
	x28, x29 := strings.Repeat("x", 28), strings.Repeat("x", 29)
	scalars := "export const metadata = {\n  title: 'Bulletproof React',\n" +
		"  description: 'Showcasing Best Practices For Building React Applications',\n" +
		"  at30: '" + x28 + "',\n  at31: '" + x29 + "',\n  tmpl: `tmpl`,\n  sub: `a${b}`,\n  multi: `one\ntwo`,\n" +
		"  count: 3,\n  strict: true,\n  off: false,\n  none: null,\n  unset: undefined,\n  ref: Home,\n" +
		"  env: process.env.NODE_ENV,\n  call: getTitle(),\n};\n"
	metadata := "export const metadata = { title: 'Bulletproof React', description: ..., at30: '" + x28 + "', at31: ..., " +
		"tmpl: `tmpl`, sub: ..., multi: ..., count: 3, strict: true, off: false, none: null, unset: undefined, ref: Home, " +
		"env: process.env.NODE_ENV, call: getTitle() }"
	assert.Equal(t, []string{metadata}, distillES(t, "meta.js", scalars, esDefault))
	zod := "export const ZOD = {\n  imports: ['import { z } from \"zod\"'],\n  schemaType: \"z.object\" as const,\n" +
		"  kind: \"" + strings.Repeat("k", 20) + "\" as const,\n};\n"
	assert.Equal(t, []string{metadata, "export const ZOD = { imports: [...], schemaType: \"z.object\" as const, kind: ... as const }"},
		distillES(t, "meta.ts", scalars+zod, esDefault))
	file, err = typescript.NewProcessor().ProcessWithOptions(context.Background(), strings.NewReader(scalars+zod), "meta.ts", esDefault)
	require.NoError(t, err)
	out = structuredOutputs(t, file)
	assert.Contains(t, out["jsonl"], `"default":"{ title: 'Bulletproof React', description: ..., at30: `)
	assert.Contains(t, out["xml"], `schemaType: &#34;z.object&#34; as const`)

	// A spread that does not fit reads by its kind, never `......` (review L3).
	spread := "export const config = {\n  name: 'app',\n  ...(process.env.NODE_ENV === 'production' && {\n    minify: true,\n  }),\n" +
		"  // comment\n  plugins: [react()],\n  ...defaults\n    .base,\n  ...makeDefaults({\n    a: 1, // c\n  }),\n};\n"
	for _, name := range []string{"sp.js", "sp.ts"} {
		assert.Equal(t, []string{"export const config = { name: 'app', ...(...), plugins: [...], ...defaults.base, ...makeDefaults(...) }"},
			distillES(t, name, spread, esDefault), name)
	}
}

// JSX text that spans lines joins by JSX's own rule, so a value or a
// signature never holds a line break (review M1: the reviewer's inputs
// printed `() => (<p>` and two more lines), in a variable, a class field, a
// wrapper call and `export default`, JS and TS, and in the structured
// formats.
func TestESJSXTextJoinsOnOneLine(t *testing.T) {
	tsx := "export const Empty: React.FC = () => (\n  <p>\n    No items\n  </p>\n);\n" +
		"export class List {\n  empty = () => (\n    <p>\n      No items\n    </p>\n  );\n}\n"
	assert.Equal(t, []string{"export const Empty: React.FC = () => (<p>No items</p>)", "",
		"export class List {", "    public empty = () => (<p>No items</p>)", "}"}, distillES(t, "jx.tsx", tsx, esDefault))
	jsx := "import React, { memo } from 'react';\nexport class Hello extends React.Component {\n  render = () => (\n    <h1>\n      Hello\n      world\n    </h1>\n  );\n}\n" +
		"export const Memo = memo(() => (\n  <h1>\n    Hi\n    there\n  </h1>\n));\nexport default () => (\n  <p>\n    a\n    b\n  </p>\n);\n"
	want := []string{"import React, { memo } from 'react'", "", "export class Hello extends React.Component {",
		"    render = () => (<h1>Hello world</h1>)", "}", "export const Memo = memo(() => (<h1>Hi there</h1>))",
		"export default () => (<p>a b</p>)"}
	assert.Equal(t, want, distillES(t, "j1.jsx", jsx, esDefault))
	want[3] = "    public render = () => (<h1>Hello world</h1>)"
	assert.Equal(t, want, distillES(t, "j1.tsx", jsx, esDefault))
	// A parameter default too, in JavaScript (as written before) as in
	// TypeScript; a comma after a hole stays.
	params := "export function f(render = () => (\n  <p>\n    No items\n  </p>\n), a = [\n  1,,\n]) {}\n"
	for _, name := range []string{"p.jsx", "p.tsx"} {
		assert.Equal(t, []string{"export function f(render = () => (<p>No items</p>), a = [1,,])"}, distillES(t, name, params, esDefault), name)
	}

	file, err := typescript.NewProcessor().ProcessWithOptions(context.Background(), strings.NewReader(tsx), "jx.tsx", esDefault)
	require.NoError(t, err)
	out := structuredOutputs(t, file)
	value, err := json.Marshal("() => (<p>No items</p>)") // escapes < > as the jsonl formatter does
	require.NoError(t, err)
	assert.Contains(t, out["jsonl"], `"default":`+string(value))
	assert.NotContains(t, out["jsonl"], `\n`)
	assert.Contains(t, out["xml"], `default="() =&gt; (&lt;p&gt;No items&lt;/p&gt;)"`)
}

// Every value, name and signature part that the default mode prints holds no
// line break (review M1): over the TypeScript and JavaScript snapshot
// sources, the conformance samples and inputs with JSX text and literals
// that span lines.
func TestESDefaultModeValuesHoldNoLineBreak(t *testing.T) {
	var paths []string
	for _, pattern := range []string{"../../testdata/typescript/*/source.*", "../../testdata/javascript/*/source.*",
		"../conformance/testdata/typescript/sample.*", "../conformance/testdata/javascript/sample.*"} {
		matches, err := filepath.Glob(pattern)
		require.NoError(t, err)
		paths = append(paths, matches...)
	}
	require.GreaterOrEqual(t, len(paths), 12)
	extra := "export const a = () => (\n  <p>\n    text\n  </p>\n);\nexport const b = {\n  t: `x\ny`,\n  ...(c && {\n    d: 1,\n  }),\n  e: (\n    <i>\n      f\n    </i>\n  ),\n" +
		"  r: () => (\n    <b>\n      g\n    </b>\n  ),\n};\nexport default memo(() => (\n  <p>\n    x\n  </p>\n));\n" +
		"export class K {\n  [\n    k\n  ] = (\n    <p>\n      y\n    </p>\n  );\n  m(p = (\n    <p>\n      z\n    </p>\n  )) {}\n}\n"
	check := func(name string, file *ir.DistilledFile) {
		var walk func(ir.DistilledNode)
		walk = func(node ir.DistilledNode) {
			var texts []string
			switch n := node.(type) {
			case *ir.DistilledField:
				texts = append(texts, n.Name, n.DefaultValue, n.Implementation)
			case *ir.DistilledExport:
				texts = append(texts, n.Value, n.Implementation)
			case *ir.DistilledFunction:
				texts = append(texts, n.Name)
				for _, p := range n.Parameters {
					texts = append(texts, p.Name, p.DefaultValue)
				}
			}
			for _, s := range texts {
				assert.NotContains(t, s, "\n", "%s: %T", name, node)
			}
			for _, child := range node.GetChildren() {
				walk(child)
			}
		}
		walk(file)
	}
	for _, path := range paths {
		src, err := os.ReadFile(path)
		require.NoError(t, err)
		name := filepath.Base(path)
		if strings.HasSuffix(name, ".js") || strings.HasSuffix(name, ".jsx") {
			file, err := javascript.NewProcessor().ProcessWithOptions(context.Background(), strings.NewReader(string(src)), name, esDefault)
			require.NoError(t, err)
			check(path, file)
		} else {
			file, err := typescript.NewProcessor().ProcessWithOptions(context.Background(), strings.NewReader(string(src)), name, esDefault)
			require.NoError(t, err)
			check(path, file)
		}
	}
	for _, name := range []string{"extra.jsx", "extra.tsx"} {
		var file *ir.DistilledFile
		var err error
		if name == "extra.jsx" {
			file, err = javascript.NewProcessor().ProcessWithOptions(context.Background(), strings.NewReader(extra), name, esDefault)
		} else {
			file, err = typescript.NewProcessor().ProcessWithOptions(context.Background(), strings.NewReader(extra), name, esDefault)
		}
		require.NoError(t, err)
		check(name, file)
	}
}

// A function in parentheses or with `as T`, `satisfies T` or `!` prints its
// signature with the wrapper (review L1: bulletproof-react's
// getServerSideProps printed `... satisfies GetServerSideProps<...>`).
func TestESWrappedFunctionKeepsItsSignature(t *testing.T) {
	src := "export const getServerSideProps = (async ({ query, req }) => {\n  return { props: {} };\n}) satisfies GetServerSideProps<DiscussionPageProps>;\n" +
		"export const h = ((a: number) => {\n  return a;\n}) as Handler;\nexport const k = (async (x) => {\n  return x;\n})!;\n"
	assert.Equal(t, []string{
		"export const getServerSideProps = (async ({ query, req }) => {...}) satisfies GetServerSideProps<DiscussionPageProps>",
		"export const h = ((a: number) => {...}) as Handler",
		"export const k = (async (x) => {...})!",
	}, distillES(t, "s1.ts", src, esDefault))
}

// A destructured require stays when the printed text uses a name its
// pattern binds (review M2), as does a require with a type; one whose names
// are unused goes.
func TestESDestructuredRequireStays(t *testing.T) {
	src := "const {\n  readFile = null,\n  ...fsRest\n} = require('fs');\nconst { join: joinPath, sep } = require('path');\n" +
		"const { a: { deep } } = require('deep');\nconst [first] = require('arr');\nconst { gone } = require('gone');\n" +
		"export function use(x = readFile, y = fsRest, z = joinPath, w = deep, v = first) {}\n"
	want := []string{
		"const { readFile = null, ...fsRest } = require('fs')",
		"const { join: joinPath, sep } = require('path')",
		"const { a: { deep } } = require('deep')",
		"const [first] = require('arr')",
		"export function use(x = readFile, y = fsRest, z = joinPath, w = deep, v = first)",
	}
	assert.Equal(t, want, distillES(t, "i3.js", src, esDefault))
	assert.Equal(t, want, distillES(t, "i3.ts", src, esAll))
	assert.Equal(t, []string{"const x: Foo = require('m')", "export function f(a = x)"},
		distillES(t, "rq2.ts", "const x: Foo = require('m');\nconst y: Bar = require('n');\nexport function f(a = x) {}\n", esAll))
}

// A class or interface that opens the file prints no blank line above it,
// also when every import above it is filtered out; one further down is set
// off by a blank line, unless its doc comment is above it.
func TestESFileDoesNotOpenWithABlankLine(t *testing.T) {
	src := "import { X } from 'x'\nexport class A {\n}\nexport const b = 1\nexport class C {\n}\n/** D doc */\nexport class D {\n}\n"
	want := []string{"export class A {", "}", "export const b = 1", "", "export class C {", "}", "/** D doc */", "export class D {", "}"}
	assert.Equal(t, want, distillES(t, "blank.js", src, esDefault))
	assert.Equal(t, want, distillES(t, "blank.ts", src, esDefault))
	assert.Equal(t, []string{"export interface I {", "}"}, distillES(t, "i.ts", "export interface I {}\n", esDefault))
}
