package esutil

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/janreges/ai-distiller/internal/ir"
	"github.com/janreges/ai-distiller/internal/language/tsparse"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	sitter "github.com/tree-sitter/go-tree-sitter"
	tree_sitter_javascript "github.com/tree-sitter/tree-sitter-javascript/bindings/go"
	typescript "tree-sitter-typescript"
)

// firstStatement parses src with the TSX grammar (or JavaScript's when js is
// set) and calls fn with the program's first statement.
func firstStatement(t *testing.T, src string, js bool, fn func(stmt *sitter.Node, source []byte)) {
	t.Helper()
	lang := sitter.NewLanguage(typescript.LanguageTSX())
	if js {
		lang = sitter.NewLanguage(tree_sitter_javascript.Language())
	}
	parser, err := tsparse.NewParser(lang)
	require.NoError(t, err)
	defer parser.Close()
	tree, err := tsparse.Parse(context.Background(), parser, []byte(src))
	require.NoError(t, err)
	defer tree.Close()
	stmt := tree.RootNode().NamedChild(0)
	require.NotNil(t, stmt)
	fn(stmt, []byte(src))
}

// initializer returns the value of the first declarator of a const statement.
func initializer(stmt *sitter.Node) *sitter.Node {
	return stmt.NamedChild(0).ChildByFieldName("value")
}

func TestSignature(t *testing.T) {
	for _, tc := range []struct{ src, want string }{
		{"const a = forwardRef<HTMLButtonElement, ButtonProps>(({ variant = \"a\", ...props }, ref) => {\n  return <button ref={ref} {...props} />;\n});",
			`forwardRef<HTMLButtonElement, ButtonProps>(({ variant = "a", ...props }, ref) => {...})`},
		{"const a = memo(function List<T>({ items }: { items: T[] }) { return <ul/>; });",
			"memo(function List<T>({ items }: { items: T[] }) {...})"},
		// A function keeps its arrow or keyword, its body in braces read
		// {...}; an expression body stays while the signature fits
		// MaxValueLen (joined over lines), else it reads ...
		{"const a = <T,>(x: T): T => x;", "<T,>(x: T): T => x"},
		{"const a = async (endpoint: string) => { await get(endpoint); };", "async (endpoint: string) => {...}"},
		{"const a = x => x * 2;", "x => x * 2"},
		{"const a = (x) => " + strings.Repeat("y", MaxValueLen) + ";", "(x) => ..."},
		{"const a = debounce((e) =>\n  update(e), 300);", "debounce((e) => update(e), 300)"},
		{"const a = { setToken: _token => { token = _token; } };", "{ setToken: _token => {...} }"},
		{"const a = connect(async state => state.a, () => ({}))(View);", "connect(async state => state.a, () => ({}))(View)"},
		{"const a = useCallback((e: Event) => {\n  go(e);\n}, [go]);", "useCallback((e: Event) => {...}, [go])"},
		{"const a = debounce((e) => {\n  update(e)\n}, 300);", "debounce((e) => {...}, 300)"},
		{"const a = forwardRef((props, ref) => {\n  return <input ref={ref} {...props} />\n});", "forwardRef((props, ref) => {...})"},
		// A chain broken before its `.` or `?.` joins without a space.
		{"const a = z\n  .string()\n  ?.refine((v) => {\n    return v;\n  });", "z.string()?.refine((v) => {...})"},
		{"const a = connect(\n  mapState, // state\n  mapDispatch,\n)(function View() { return null; });",
			"connect(mapState, mapDispatch)(function View() {...})"},
		{"const a = styled.div(({ theme }) => ({ color: theme.c }));", "styled.div(({ theme }) => ({ color: theme.c }))"},
		{"const a = { get() { return 1; }, b: 2 };", "{ get(), b: 2 }"},
		// A string or template literal that spans lines reads as its quotes
		// around three dots, so the signature stays on one line.
		{"const a = tag(`line one\n  line two`, (x) => x);", "tag(`...`, (x) => x)"},
		{"const a = wrap((t = `a\nb`, u = 'x\\\ny', v = `one line`) => t);", "wrap((t = `...`, u = '...', v = `one line`) => t)"},
		// JSX text that spans lines joins by JSX's own rule: the whitespace
		// next to its line breaks goes, the lines are joined by one space
		// (review M1: it printed over lines).
		{"const a = () => (\n  <p>\n    No items\n  </p>\n);", "() => (<p>No items</p>)"},
		{"const a = memo(() => (\n  <h1>\n    Hi\n\n    there\n  </h1>\n));", "memo(() => (<h1>Hi there</h1>))"},
		{"const a = () => (\n  <p>\n    Hello {name}!\n    Bye\n  </p>\n);", "() => (<p>Hello {name}! Bye</p>)"},
		{"const a = () => (\n  <p>\n    <b>Hi</b>\n    there\n  </p>\n);", "() => (<p><b>Hi</b>there</p>)"},
		// Any other token that spans lines reads ...: a template literal type.
		{"const a = (x: `a\nb`) => x;", "(x: `...`) => x"},
		// In a call that takes a function, an object literal argument over
		// MaxValueLen reads {...}, at any depth; a shorter one stays.
		{"const a = core.$constructor<T>(\"T\", (inst, def) => { init(); }, {\n  check(...chks) { return 1; },\n  with(...chks) { return 2; },\n" +
			"  clone(def, params) { return 3; },\n  brand() {},\n  register(reg, meta) {},\n});", `core.$constructor<T>("T", (inst, def) => {...}, {...})`},
		{"const a = make(\"N\", (inst) => {}, util.derived({ minValue: (inst) => 1 }, {\n  gt(value, params) {}, gte(value, params) {},\n" +
			"  lt(value, params) {}, lte(value, params) {}, positive(params) {},\n}));", `make("N", (inst) => {}, util.derived({ minValue: (inst) => 1 }, {...}))`},
		{"const a = useStore((s) => s.a, { equal: shallow });", "useStore((s) => s.a, { equal: shallow })"},
		// A call that takes no function keeps its arguments.
		{"const a = defineConfig({ plugins: [react()], test: { environment: 'jsdom', setupFiles: './setup.ts', coverage: { provider: 'v8' } } });",
			"defineConfig({ plugins: [react()], test: { environment: 'jsdom', setupFiles: './setup.ts', coverage: { provider: 'v8' } } })"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			firstStatement(t, tc.src, false, func(stmt *sitter.Node, source []byte) {
				assert.Equal(t, tc.want, Signature(initializer(stmt), source))
			})
		})
	}
}

func TestJSXText(t *testing.T) {
	for text, want := range map[string]string{
		"No items":                  "No items",
		"\n    No items\n  ":        "No items",
		"\n    Hello ":              "Hello ",
		"!\n    Bye\n  ":            "! Bye",
		" a \n  b  c \n\n \t\n  d ": " a b  c d ",
		"\r\n  one\r\n  two\r\n":    "one two",
		"\n   \n  ":                 "",
		"\tTabbed\n\tnext\t":        " Tabbed next ", // a tab is a space
	} {
		assert.Equal(t, want, jsxText(text), "%q", text)
	}
}

// A function in parentheses or with `as T`, `satisfies T` or `!` prints its
// signature with the wrapper (review L1: bulletproof-react's
// getServerSideProps printed `... satisfies GetServerSideProps<...>`).
func TestInitializerWrappedFunction(t *testing.T) {
	for _, tc := range []struct{ src, want string }{
		{"const a = (async ({ query, req }) => {\n  return { props: {} };\n}) satisfies GetServerSideProps<DiscussionPageProps>;",
			"(async ({ query, req }) => {...}) satisfies GetServerSideProps<DiscussionPageProps>"},
		{"const a = ((a: number) => {\n  return a;\n}) as Handler;", "((a: number) => {...}) as Handler"},
		{"const a = (async (x) => {\n  return x;\n})!;", "(async (x) => {...})!"},
		{"const a = ((x) =>\n  x + 1);", "((x) => x + 1)"},
	} {
		firstStatement(t, tc.src, false, func(stmt *sitter.Node, source []byte) {
			value, whole := Initializer(initializer(stmt), source)
			assert.Equal(t, tc.want, value, tc.src)
			assert.Equal(t, strings.TrimSuffix(strings.TrimPrefix(tc.src, "const a = "), ";"), whole)
		})
	}
}

// A name that spans lines joins on one line; one on one line is as written.
func TestOneLine(t *testing.T) {
	firstStatement(t, "class K {\n  [\n    Symbol.for(\"k\") // the key\n  ] = 9;\n  [ /* c */ k ] = 1;\n}", false, func(stmt *sitter.Node, source []byte) {
		body := stmt.ChildByFieldName("body")
		assert.Equal(t, `[Symbol.for("k")]`, OneLine(body.NamedChild(0).ChildByFieldName("name"), source))
		assert.Equal(t, "[ /* c */ k ]", OneLine(body.NamedChild(1).ChildByFieldName("name"), source))
	})
}

func TestValue(t *testing.T) {
	long := strings.Repeat("x", MaxValueLen)
	for _, tc := range []struct {
		src, want string
		elided    bool
	}{
		// Short and on one line: as written.
		{"const a = { a: 1, b: \"x\" };", `{ a: 1, b: "x" }`, false},
		{"const a = [1, 2];", "[1, 2]", false},
		{"const a = 'short';", "'short'", false},
		// The cap counts characters, not bytes: 60 characters, 81 bytes.
		{"const a = \"Příliš žluťoučký kůň úpěl ďábelské ódy, říká se v češtině.\";",
			"\"Příliš žluťoučký kůň úpěl ďábelské ódy, říká se v češtině.\"", false},
		{"const a = {\n  msg: \"Příliš žluťoučký kůň úpěl ďábelské ódy, říká se.\",\n};",
			"{ msg: \"Příliš žluťoučký kůň úpěl ďábelské ódy, říká se.\" }", true},
		{"const a = new Map<string, \"žluťoučký kůň úpěl ďábelské ódy, říká se v češtině\">(\n  [[1, 2]], // c\n);",
			"new Map<string, \"žluťoučký kůň úpěl ďábelské ódy, říká se v češtině\">(...)", true},
		{"const a = '" + strings.Repeat("ž", MaxValueLen-2) + "';", "'" + strings.Repeat("ž", MaxValueLen-2) + "'", false},
		{"const a = '" + strings.Repeat("ž", MaxValueLen-1) + "';", "...", true},
		// Over several lines only by layout and short once joined: joined,
		// the bodies of the functions in it as written.
		{"const a = {\n  a: 1,\n  b: \"x\",\n};", `{ a: 1, b: "x" }`, true},
		{"const a = [\n  1,\n  2,\n];", "[1, 2]", true},
		{"const a = {\n  a: 1,\n} as const;", "{ a: 1 } as const", true},
		{"const a = connect(\n  a,\n  b,\n)(View);", "connect(a, b)(View)", true},
		{"const a = z\n  .object({\n    name: z.string(),\n  })\n  .strict();", "z.object({ name: z.string() }).strict()", true},
		{"const a = cond\n  ? 1\n  : 2;", "cond ? 1 : 2", true},
		{"const a = {\n  on: () => go(1),\n};", "{ on: () => go(1) }", true},
		{"const a = {\n  get v() { return 1 },\n};", "{ get v() { return 1 } }", true},
		// A body in braces that spans lines is left out: only a line break
		// separates its statements (by ASI `return\n this.v` returns
		// nothing). A method keeps its signature; a function value keeps its
		// arrow or keyword, the body read {...}. A class body that spans
		// lines reads {...}.
		{"const a = {\n  get value() {\n    return\n      this.v\n  },\n};", "{ get value() }", true},
		{"const a = {\n  inc() {\n    this.n++\n    this.save()\n  },\n};", "{ inc() }", true},
		{"const a = {\n  f: (x: number): void => {\n    a()\n    b()\n  },\n};", "{ f: (x: number): void => {...} }", true},
		{"const a = [\n  function () {\n    a()\n    b()\n  },\n];", "[function () {...}]", true},
		{"const a = {\n  g: async function* gen() {\n    yield 1\n    yield 2\n  },\n};", "{ g: async function* gen() {...} }", true},
		{"const a = (() => {\n  const x = 1\n  return x\n})();", "(() => {...})()", true},
		{"const a = (async () => {\n  await go()\n})();", "(async () => {...})()", true},
		{"const a = class {\n  a = 1\n  b = 2\n};", "class {...}", true},
		{"const a = class extends Base {\n  x = 1;\n};", "class extends Base {...}", true},
		{"const a = {\n  K: class { a = 1; b = 2 },\n};", "{ K: class { a = 1; b = 2 } }", true},
		// An arrow function whose body is an expression has no statements:
		// it joins whole over several lines, a body in braces inside it
		// following the rule above.
		{"const a = [\n  (x) =>\n    x + 1,\n];", "[(x) => x + 1]", true},
		{"const a = [\n  (Story) => (\n    <Router>\n      <Story />\n    </Router>\n  ),\n];", "[(Story) => (<Router><Story /></Router>)]", true},
		{"const a = [\n  (xs) =>\n    xs.map((x) => {\n      a(x)\n      b(x)\n    }),\n];", "[(xs) => xs.map((x) => {...})]", true},
		{"const a = {\n  a,\n  ...rest,\n};", "{ a, ...rest }", true},
		{"const a = (\n  <A b=\"c\" />\n);", `(<A b="c" />)`, true},
		// A line break between JSX children is no whitespace in JSX.
		{"const a = (\n  <Router>\n    <Story />\n  </Router>\n);", "(<Router><Story /></Router>)", true},
		// ... and when that is too long, with only the bodies written on one
		// line, then with none: {...} in braces, ... for an expression.
		{"const a = {\n  Articles,\n  Auth,\n  Comments,\n  Profile,\n  Tags,\n  setToken: _token => { token = _token; }\n};",
			"{ Articles, Auth, Comments, Profile, Tags, setToken: _token => {...} }", true},
		{"const a = {\n  onClick: () => {\n    doIt()\n    log()\n  },\n  onKey: (e) => e.key,\n  render: (Story) => (\n    <Router>\n      <Story />\n    </Router>\n  ),\n};",
			"{ onClick: () => {...}, onKey: (e) => e.key, render: (Story) => ... }", true},
		{"const a = {\n  onClick: () => { doIt(); log() },\n  onKey: (e) => e.key,\n  render: (Story) => (<Router><Story /></Router>),\n};",
			"{ onClick: () => {...}, onKey: (e) => ..., render: (Story) => ... }", true},
		// A comment, or a literal whose content holds a line break, is not
		// layout: an object literal's shape, else a placeholder.
		{"const a = {\n  a: 1, // one\n};", "{ a: 1 }", true},
		{"const a = {\n  /** doc */\n  a: 1,\n};", "{ a: 1 }", true},
		{"const a = [\n  `x\ny`,\n];", "[...]", true},
		{"const a = [\n  'x\\\ny',\n];", "[...]", true},
		{"const a = [\n  `${\n    x\n  }`,\n];", "[...]", true},
		// JSX text joins by JSX's own rule (review M1).
		{"const a = (\n  <p>\n    text\n    more\n  </p>\n);", "(<p>text more</p>)", true},
		// A trailing comma goes, a comma after a hole stays (`[1,,]` holds
		// two elements, `[1,]` one).
		{"const a = [\n  1,,\n];", "[1,,]", true},
		{"const a = [\n  1, ,\n];", "[1, ,]", true},
		{"const a = [\n  ,\n];", "[,]", true},
		{"const a = [\n  , 2,\n];", "[, 2]", true},
		{"const a = `\nmulti\n`;", "...", true},
		{"const a = styled.div`\n  color: red;\n`;", "styled.div`...`", true},
		{"const a = new Foo.Bar<T>(\n  1,\n).baz(/* none */);", "new Foo.Bar<T>(...).baz()", true},
		// Over the cap, on one line or joined: an object literal's shape, else
		// a placeholder of its kind.
		{"const a = '" + long + "';", "...", true},
		{"const a = {\n  a: " + long + ",\n};", "{ a: ... }", true},
		{"const a = [\n  " + long + ",\n];", "[...]", true},
		{"const a = {\n  a: " + long + ",\n} as const;", "{ a: ... } as const", true},
		{"const a = {\n  a: " + long + ",\n} satisfies Record<string, number>;", "{ a: ... } satisfies Record<string, number>", true},
		{"const a = {\n  a: " + long + ",\n} as unknown as Record<string, number>;", "{ a: ... } as unknown as Record<string, number>", true},
		{"const a = {\n  [k]: " + long + ",\n  ...rest,\n};", "{...}", true},
		{"const a = {\n  a: " + long + ",\n} satisfies Record<string, " + long + ">;", "{ a: ... }", true},
		{"const a = (cond\n  ? " + long + "\n  : b) as typeof zustand.createStore;", "... as typeof zustand.createStore", true},
		{"const a = configureStore({\n  reducer: " + long + ",\n});", "configureStore(...)", true},
		{"const a = createSlice<State>({ name: '" + long + "' });", "createSlice<State>(...)", true},
		{"const a = z\n  .object({\n    name: z.string(" + long + "),\n  })\n  .strict();", "z.object(...).strict()", true},
		{"const a = connect(mapState, mapDispatch)(\n  " + long + ",\n);", "connect(mapState, mapDispatch)(...)", true},
		{"const a = api?.get!<T>(\n  " + long + ",\n);", "api?.get!<T>(...)", true},
		{"const a = new Map([\n  ['" + long + "', 1],\n]);", "new Map(...)", true},
		// Anything else, or a placeholder over the cap: three dots.
		{"const a = 1 +\n  " + long + ";", "...", true},
		{"const a = cond\n  ? " + long + "\n  : 2;", "...", true},
		{"const a = obj[key](\n  " + long + ",\n);", "obj[key](...)", true},
		{"const a = obj[\n  key\n](" + long + ");", "...", true},
		{"const a = " + long + "." + long + "(\n  1,\n);", "...", true},
	} {
		t.Run(tc.src, func(t *testing.T) {
			firstStatement(t, tc.src, false, func(stmt *sitter.Node, source []byte) {
				got, elided := Value(initializer(stmt), source)
				assert.Equal(t, tc.want, got)
				assert.Equal(t, tc.elided, elided)
			})
		})
	}
	// The JavaScript grammar gives the same nodes.
	firstStatement(t, "const a = {\n  a: 1,\n};", true, func(stmt *sitter.Node, source []byte) {
		got, elided := Value(initializer(stmt), source)
		assert.Equal(t, "{ a: 1 }", got)
		assert.True(t, elided)
	})
	firstStatement(t, "const a = {\n  a: 1, // one\n};", true, func(stmt *sitter.Node, source []byte) {
		got, _ := Value(initializer(stmt), source)
		assert.Equal(t, "{ a: 1 }", got)
	})
}

// An object literal over the cap with a named member prints its shape: its
// members in source order, each value left out by its kind, a function with
// its signature (the tester's repro from react-redux-realworld's agent.js
// printed {...}), a short scalar as written.
func TestValueObjectShape(t *testing.T) {
	agent := "const requests = {\n" +
		"  del: url =>\n    superagent.del(`${API_ROOT}${url}`).use(tokenPlugin).then(responseBody),\n" +
		"  get: url =>\n    superagent.get(`${API_ROOT}${url}`).use(tokenPlugin).then(responseBody),\n" +
		"  put: (url, body) =>\n    superagent.put(`${API_ROOT}${url}`, body).use(tokenPlugin).then(responseBody),\n" +
		"  save: (user) => {\n    a(user)\n    b(user)\n  },\n" +
		"};"
	long := strings.Repeat("x", MaxValueLen)
	for _, tc := range []struct{ src, want string }{
		{agent, "{ del: url => ..., get: url => ..., put: (url, body) => ..., save: (user) => {...} }"},
		// A method keeps its signature; a short scalar prints as written; a
		// nested object, an array, a call, `new` and anything else read their
		// placeholder; a shorthand member and a short spread print as written,
		// a long spread its placeholder.
		{"const a = {\n  current() {\n    return get('/user')\n  },\n  get value(): number { return this.v },\n" +
			"  async *gen(n: number) {},\n  fn: function named(x) { return x },\n  cast: ((a) => a) as Fn,\n  home: { path: '/', title: 'Home' },\n" +
			"  list: [1, 2, 3],\n  store: configureStore({ reducer }),\n  map: new Map(),\n  n: 1,\n  s: '" + long + "',\n" +
			"  'quoted-key': 2,\n  [computed]: 3,\n  short,\n  ...defaults,\n  ...make({\n    a: 1,\n  }),\n};",
			"{ current(), get value(): number, async *gen(n: number), fn: function named(x) {...}, cast: ((a) => ...) as Fn, " +
				"home: {...}, list: [...], store: configureStore(...), map: new Map(), n: 1, s: ..., 'quoted-key': 2, [computed]: 3, " +
				"short, ...defaults, ...make(...) }"},
		// A short scalar is a string, a template literal without a
		// substitution, a number, true, false, null, undefined, a name or a
		// plain member chain; anything else reads its placeholder.
		{"const a = {\n  single: 'str',\n  double: \"str\",\n  tmpl: `tmpl`,\n  sub: `a${b}`,\n  int: 42,\n  neg: -1.5e3,\n" +
			"  hex: 0xff,\n  yes: true,\n  no: false,\n  nil: null,\n  undef: undefined,\n  name: someName,\n  chain: a.b.c,\n" +
			"  self: this.x,\n  opt: a?.b,\n  index: a[b],\n  call: a.b(),\n  not: !a,\n  sum: 1 + 2,\n  re: /x/,\n};",
			"{ single: 'str', double: \"str\", tmpl: `tmpl`, sub: ..., int: 42, neg: -1.5e3, hex: 0xff, yes: true, no: false, " +
				"nil: null, undef: undefined, name: someName, chain: a.b.c, self: this.x, opt: ..., index: ..., call: a.b(), " +
				"not: ..., sum: ..., re: ... }"},
		// At most MaxScalarLen characters (not bytes), on one line.
		{"const a = {\n  at: '" + strings.Repeat("x", MaxScalarLen-2) + "',\n  over: '" + strings.Repeat("x", MaxScalarLen-1) + "',\n" +
			"  wide: '" + strings.Repeat("\u010d", MaxScalarLen-2) + "',\n  id: " + strings.Repeat("i", MaxScalarLen) + ",\n" +
			"  idOver: " + strings.Repeat("i", MaxScalarLen+1) + ",\n  lines: 'a\\\nb',\n  tmplLines: `a\nb`,\n};",
			"{ at: '" + strings.Repeat("x", MaxScalarLen-2) + "', over: ..., wide: '" + strings.Repeat("\u010d", MaxScalarLen-2) + "', " +
				"id: " + strings.Repeat("i", MaxScalarLen) + ", idOver: ..., lines: ..., tmplLines: ... }"},
		// `as T` stays with a scalar and counts toward its length; `satisfies`
		// does not make a scalar.
		{"const a = {\n  schemaType: \"z.object\" as const,\n  typed: x as Foo<T>,\n  twice: 'x' as unknown as T,\n" +
			"  at: \"" + strings.Repeat("x", MaxScalarLen-len(`"" as const`)) + "\" as const,\n" +
			"  over: \"" + strings.Repeat("x", MaxScalarLen-len(`"" as const`)+1) + "\" as const,\n  sat: 'x' satisfies T,\n};",
			"{ schemaType: \"z.object\" as const, typed: x as Foo<T>, twice: 'x' as unknown as T, " +
				"at: \"" + strings.Repeat("x", MaxScalarLen-len(`"" as const`)) + "\" as const, over: ... as const, sat: ... satisfies T }"},
		// A spread that does not fit as written reads by its kind, never
		// `......` (review L3).
		{"const config = {\n  name: 'app',\n  ...(process.env.NODE_ENV === 'production' && {\n    minify: true,\n  }),\n  plugins: [react()],\n};",
			"{ name: 'app', ...(...), plugins: [...] }"},
		{"const a = {\n  ..." + long + ",\n  ...this.props\n    .defaults,\n  ...[\n    1,\n    2,\n  ],\n  ...new Map(\n    [[1, 2]],\n  ),\n  ...{\n    a: 1, // c\n  },\n  ...(cond ? a : " + long + "),\n  b: 1,\n};",
			"{ ..." + long + ", ...this.props.defaults, ...[...], ...new Map(...), ...{...}, ...(...), b: 1 }"},
		// The wrappers stay.
		{"const paths = {\n  home: {\n    path: '/',\n    getHref: () => '/',\n  },\n  auth: {\n    login: { path: '/auth/login' },\n  },\n} as const;",
			"{ home: {...}, auth: {...} } as const"},
		{"const q = {\n  queries: {\n    refetchOnWindowFocus: false,\n    retry: false,\n    staleTime: 1000 * 60,\n  },\n} satisfies DefaultOptions;",
			"{ queries: {...} } satisfies DefaultOptions"},
	} {
		for _, js := range []bool{false, true} {
			if js && (strings.Contains(tc.src, ": number") || strings.Contains(tc.src, " as ") || strings.Contains(tc.src, "satisfies")) {
				continue // TypeScript only
			}
			firstStatement(t, tc.src, js, func(stmt *sitter.Node, source []byte) {
				got, elided := Value(initializer(stmt), source)
				assert.Equal(t, tc.want, got, tc.src)
				assert.True(t, elided)
			})
		}
	}
}

// The shape is at most MaxShapeLen characters long: the members that would
// make it longer read a final `...`; a member that does not fit alone leaves
// a placeholder.
func TestValueObjectShapeBound(t *testing.T) {
	var b strings.Builder
	b.WriteString("const dict = {\n")
	for i := 0; i < 500; i++ {
		fmt.Fprintf(&b, "  key%03d: %d,\n", i, i)
	}
	b.WriteString("};")
	firstStatement(t, b.String(), false, func(stmt *sitter.Node, source []byte) {
		got, _ := Value(initializer(stmt), source)
		assert.True(t, strings.HasPrefix(got, "{ key000: 0, key001: 1, "), got)
		assert.True(t, strings.HasSuffix(got, ", ... }"), got)
		assert.LessOrEqual(t, width(got), MaxShapeLen)
		assert.Greater(t, width(got), MaxShapeLen-len(", key000: 000"), got)
	})
	// Exactly at the bound: every member, no final `...`.
	fill := MaxShapeLen - len("{ a: 1, b: function () {...} }")
	exact := "const a = {\n  a: 1,\n  b: function (" + strings.Repeat("p", fill) + ") {\n    go()\n  },\n};"
	firstStatement(t, exact, false, func(stmt *sitter.Node, source []byte) {
		got, _ := Value(initializer(stmt), source)
		assert.Equal(t, MaxShapeLen, width(got))
		assert.True(t, strings.HasSuffix(got, ") {...} }"), got)
	})
	// One character over: the last member reads `...`.
	over := strings.Replace(exact, "(p", "(pp", 1)
	firstStatement(t, over, false, func(stmt *sitter.Node, source []byte) {
		got, _ := Value(initializer(stmt), source)
		assert.Equal(t, "{ a: 1, ... }", got)
	})
	// `as const satisfies T` after the shape counts toward the bound
	// (review L5: it was appended after it).
	tail := " as const satisfies Record<string, number>"
	firstStatement(t, strings.TrimSuffix(b.String(), ";")+tail+";", false, func(stmt *sitter.Node, source []byte) {
		got, _ := Value(initializer(stmt), source)
		assert.True(t, strings.HasSuffix(got, ", ... }"+tail), got)
		assert.LessOrEqual(t, width(got), MaxShapeLen)
		assert.Greater(t, width(got), MaxShapeLen-len(", key000: 000"), got)
	})
	// A first member that does not fit alone: a placeholder.
	huge := "const a = {\n  m(" + strings.Repeat("p", MaxShapeLen) + ") {\n    go()\n  },\n};"
	firstStatement(t, huge, false, func(stmt *sitter.Node, source []byte) {
		got, _ := Value(initializer(stmt), source)
		assert.Equal(t, "{...}", got)
	})
}

func TestContainsJSX(t *testing.T) {
	for src, want := range map[string]bool{
		"const a = <div />;":                           true,
		"function f() { if (x) { return <A>t</A>; } }": true,
		"const b = <>x</>;":                            true,
		"const c = 1 < 2 && d > 3;":                    false,
	} {
		firstStatement(t, src, false, func(stmt *sitter.Node, _ []byte) {
			assert.Equal(t, want, ContainsJSX(stmt), src)
		})
	}
}

func TestDeclarationModifier(t *testing.T) {
	for src, want := range map[string]ir.Modifier{
		"const a = 1;":     ir.ModifierFinal,
		"let b = 2, c;":    ir.ModifierLet,
		"var d = () => 1;": ir.ModifierVar,
	} {
		for _, js := range []bool{false, true} {
			firstStatement(t, src, js, func(stmt *sitter.Node, _ []byte) {
				assert.Equal(t, want, DeclarationModifier(stmt), src)
			})
		}
	}
	assert.Equal(t, ir.Modifier(""), DeclarationModifier(nil))
}

func TestTakesFunction(t *testing.T) {
	for src, want := range map[string]bool{
		"const a = forwardRef((p, r) => null);":         true,
		"const a = memo(function X() {});":              true,
		"const a = connect(m)(function X() {});":        true,
		"const a = (memo((x) => x) as Typed);":          true,
		"const a = useMemo(() => 1, []);":               true,
		"const a = new Pool(() => ({ data: null }));":   true,
		"const a = new Map();":                          false,
		"const a = configure({ reducer: (s) => s });":   false,
		"const a = (x) => x;":                           false,
		"const a = compose(a, b);":                      false,
		"const a = [1, 2].map((n) => n * 2).join(',');": false,
	} {
		t.Run(src, func(t *testing.T) {
			firstStatement(t, src, false, func(stmt *sitter.Node, _ []byte) {
				assert.Equal(t, want, TakesFunction(initializer(stmt)))
			})
		})
	}
}

func TestExport(t *testing.T) {
	sym := func(name, alias string) ir.ImportedSymbol { return ir.ImportedSymbol{Name: name, Alias: alias} }
	for _, tc := range []struct {
		src  string
		want *ir.DistilledExport // nil: not an export node
	}{
		{`export * from "./a";`, &ir.DistilledExport{Module: "./a", Symbols: []ir.ImportedSymbol{sym("*", "")}}},
		{`export * as ns from "./b";`, &ir.DistilledExport{Module: "./b", Symbols: []ir.ImportedSymbol{sym("*", "ns")}}},
		{`export { x, y as z } from './c';`, &ir.DistilledExport{Module: "./c", Symbols: []ir.ImportedSymbol{sym("x", ""), sym("y", "z")}}},
		{`export { q };`, &ir.DistilledExport{Symbols: []ir.ImportedSymbol{sym("q", "")}}},
		{`export type { T } from "./t";`, &ir.DistilledExport{Module: "./t", IsType: true, Symbols: []ir.ImportedSymbol{sym("T", "")}}},
		{`export { type P, V };`, &ir.DistilledExport{Symbols: []ir.ImportedSymbol{{Name: "P", IsType: true}, sym("V", "")}}},
		{`export default Inner;`, &ir.DistilledExport{IsDefault: true, Value: "Inner"}},
		{"export default memo(function L() {\n  return 1;\n});", &ir.DistilledExport{IsDefault: true, Value: "memo(function L() {...})", Implementation: "memo(function L() {\n  return 1;\n})"}},
		{`export = Foo;`, &ir.DistilledExport{Value: "Foo"}},
		{`export as namespace Lib;`, &ir.DistilledExport{Namespace: "Lib"}},
		// Declarations and class expressions are the processor's.
		{`export class K {}`, nil},
		{`export default function main() {}`, nil},
		{`export default class {}`, nil},
		// A value without a function reads joined when it spans lines only
		// by layout and fits the cap, else as a placeholder of its kind; the
		// whole value is the Implementation. A function keeps its signature
		// on one line.
		{"export default connect(\n  a,\n  b,\n)(View);", &ir.DistilledExport{IsDefault: true, Value: "connect(a, b)(View)", Implementation: "connect(\n  a,\n  b,\n)(View)"}},
		{"export default connect(\n  a, // state\n  b,\n)(View);", &ir.DistilledExport{IsDefault: true, Value: "connect(...)(...)", Implementation: "connect(\n  a, // state\n  b,\n)(View)"}},
		{"export default {\n  a: 'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',\n  b: 'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb',\n};",
			&ir.DistilledExport{IsDefault: true, Value: "{ a: ..., b: ... }", Implementation: "{\n  a: 'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',\n  b: 'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb',\n}"}},
		{"export default `\n<b>x</b>\n`;", &ir.DistilledExport{IsDefault: true, Value: "...", Implementation: "`\n<b>x</b>\n`"}},
		{"export = \"a\\\nb\";", &ir.DistilledExport{Value: "...", Implementation: "\"a\\\nb\""}},
		{"export default (t = `multi\nline`) => t;", &ir.DistilledExport{IsDefault: true, Value: "(t = `...`) => t", Implementation: "(t = `multi\nline`) => t"}},
		// `export =` has the same rule.
		{"export = {\n  alpha: 'aaaaaaaaaaaaaaaaaaaa',\n};", &ir.DistilledExport{Value: "{ alpha: 'aaaaaaaaaaaaaaaaaaaa' }", Implementation: "{\n  alpha: 'aaaaaaaaaaaaaaaaaaaa',\n}"}},
		{"export = connect(\n  aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa,\n  bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb,\n)(function V() {});",
			&ir.DistilledExport{Value: "connect(aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa, bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb)(function V() {})",
				Implementation: "connect(\n  aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa,\n  bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb,\n)(function V() {})"}},
	} {
		t.Run(tc.src, func(t *testing.T) {
			firstStatement(t, tc.src, false, func(stmt *sitter.Node, source []byte) {
				got := Export(stmt, source)
				if tc.want == nil {
					assert.Nil(t, got)
					return
				}
				require.NotNil(t, got)
				got.BaseNode = ir.BaseNode{}
				assert.Equal(t, tc.want, got)
			})
		})
	}
	// The JavaScript grammar gives the same nodes.
	firstStatement(t, `export { x as y } from "./c";`, true, func(stmt *sitter.Node, source []byte) {
		got := Export(stmt, source)
		require.NotNil(t, got)
		assert.Equal(t, []ir.ImportedSymbol{sym("x", "y")}, got.Symbols)
	})
}

func TestLocalNames(t *testing.T) {
	assert.Equal(t, []string{"q", "r"}, LocalNames(&ir.DistilledExport{Symbols: []ir.ImportedSymbol{{Name: "q"}, {Name: "r", Alias: "s"}}}))
	assert.Empty(t, LocalNames(&ir.DistilledExport{Module: "./m", Symbols: []ir.ImportedSymbol{{Name: "q"}}}))
	assert.Equal(t, []string{"Inner"}, LocalNames(&ir.DistilledExport{IsDefault: true, Value: "Inner"}))
	assert.Empty(t, LocalNames(&ir.DistilledExport{IsDefault: true, Value: "connect(a)(B)"}))
}

// A destructuring pattern binds the names it holds, not its keys or
// default values, at any depth.
func TestBoundNames(t *testing.T) {
	for _, tc := range []struct{ src, want string }{
		{"const { useUser, useLogin } = f();", "useUser useLogin"},
		{"const [a, b] = f();", "a b"},
		{"const { a = DEF, b: c, d: { e = 1 }, ...rest } = f();", "a c e rest"},
		{"const [f = () => g, [h], , ...i] = x;", "f h i"},
	} {
		for _, js := range []bool{false, true} {
			firstStatement(t, tc.src, js, func(stmt *sitter.Node, source []byte) {
				pattern := stmt.NamedChild(0).ChildByFieldName("name")
				assert.Equal(t, strings.Fields(tc.want), BoundNames(pattern, source), tc.src)
			})
		}
	}
}

// bigArray returns an array literal of n objects written as Prettier writes
// them, one property per line and a trailing comma after each element.
func bigArray(n int) string {
	var b strings.Builder
	b.WriteString("[\n")
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "  {\n    id: %d,\n    name: \"item%d\",\n  },\n", i, i)
	}
	b.WriteString("]")
	return b.String()
}

// Value and Signature take time linear in the size of the value: joining
// stops once the result is over MaxValueLen, and dropping a trailing comma
// does not copy what is written. Both were quadratic: 20,000 elements took
// 6.7 s in a whole run (80,000: 127 s), Value alone 5.5 s and Signature of
// 40,000 elements 13 s. Now Value takes under a millisecond and Signature,
// which prints all 40,000 elements, about 0.5 s; the limits leave room for a
// loaded machine running the whole suite in parallel.
func TestValueAndSignatureAreLinear(t *testing.T) {
	const limit, sigLimit = 3 * time.Second, 6 * time.Second
	array := bigArray(20000)
	firstStatement(t, "const DATA = "+array+";", false, func(stmt *sitter.Node, source []byte) {
		start := time.Now()
		got, _ := Value(initializer(stmt), source)
		assert.Equal(t, "[...]", got)
		assert.Less(t, time.Since(start), limit, "Value of a 20,000-element array")
	})
	// An object of 20,000 members: its shape stops at MaxShapeLen.
	var obj strings.Builder
	obj.WriteString("{\n")
	for i := 0; i < 20000; i++ {
		fmt.Fprintf(&obj, "  key%d: {\n    id: %d,\n    run: (x) => x + %d,\n  },\n", i, i, i)
	}
	obj.WriteString("}")
	firstStatement(t, "const DATA = "+obj.String()+";", false, func(stmt *sitter.Node, source []byte) {
		start := time.Now()
		got, _ := Value(initializer(stmt), source)
		assert.True(t, strings.HasPrefix(got, "{ key0: {...}, key1: {...}, "), got)
		assert.True(t, strings.HasSuffix(got, "{...}, ... }"), got)
		assert.Less(t, time.Since(start), limit, "Value of a 20,000-member object")
	})
	// A call that takes a function prints its whole signature; the array
	// argument stays, its trailing commas gone.
	firstStatement(t, "const DATA = make(() => {}, "+bigArray(40000)+");", false, func(stmt *sitter.Node, source []byte) {
		start := time.Now()
		sig := Signature(initializer(stmt), source)
		assert.Less(t, time.Since(start), sigLimit, "Signature of a call with a 40,000-element array")
		assert.True(t, strings.HasPrefix(sig, "make(() => {}, [{ id: 0, name: \"item0\" }, { id: 1,"), sig[:80])
		assert.True(t, strings.HasSuffix(sig, "{ id: 39999, name: \"item39999\" }])"), sig[len(sig)-80:])
	})
}
