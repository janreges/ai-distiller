package conformance

// check is one capability assertion run against a single aid invocation.
type check struct {
	Cap         string   // capability id, unique within a language
	Flags       []string // extra CLI flags
	ViaStdin    bool     // pipe the fixture to stdin; pass no path and no --lang
	Contains    []string // each must occur in stdout
	NotContains []string // none may occur in stdout
	Once        []string // each must occur exactly once in stdout
}

// fixture is one source file and the checks run against it.
type fixture struct {
	Lang   string // processor name, e.g. "typescript"
	File   string // relative to internal/conformance/testdata
	Checks []check
}

// markers are the language-specific names the standard checks look for.
type markers struct {
	Public    []string // names that must be in default output; Public[0] is the type name
	Private   []string // names that must not be in default output
	ExpandSym string   // name of the function whose body holds CONF_BODY_A
}

// standard returns the ten checks every fixture must pass.
func standard(m markers) []check {
	return []check{
		{Cap: "public-decls", Contains: m.Public},
		{Cap: "private-hidden", NotContains: append(append([]string{}, m.Private...), "CONF_PRIVATE_DOC")},
		{Cap: "body-hidden-by-default", NotContains: []string{"CONF_BODY_A", "CONF_BODY_B"}},
		{Cap: "body-with-implementation", Flags: []string{"--implementation=1"}, Contains: []string{"CONF_BODY_A", "CONF_BODY_B"}},
		{Cap: "expand-by-name", Flags: []string{"--expand=" + m.ExpandSym}, Contains: []string{"CONF_BODY_A"}, NotContains: []string{"CONF_BODY_B"}},
		{Cap: "comment-hidden-by-default", NotContains: []string{"CONF_LINE_COMMENT"}},
		{Cap: "comment-with-comments", Flags: []string{"--comments=1"}, Contains: []string{"CONF_LINE_COMMENT"}},
		{Cap: "doc-by-default", Contains: []string{"CONF_DOC_COMMENT"}},
		{Cap: "doc-off", Flags: []string{"--docstrings=0"}, NotContains: []string{"CONF_DOC_COMMENT"}},
		{Cap: "public-off", Flags: []string{"--public=0", "--private=1", "--protected=1", "--internal=1"},
			Contains: []string{m.Private[0]}, NotContains: []string{m.ExpandSym}},
		{Cap: "stdin-detect", ViaStdin: true, Contains: []string{m.Public[0]}},
	}
}

var fixtures = []fixture{
	{Lang: "python", File: "python/sample.py", Checks: append(standard(markers{
		Public:    []string{"ConfWidget", "conf_field", "conf_public", "conf_other"},
		Private:   []string{"_conf_private"},
		ExpandSym: "conf_public",
	}), check{Cap: "body-indent", Flags: []string{"--implementation=1"},
		Contains: []string{"        a = \"CONF_BODY_A\"\n        return a\n"}},
		check{Cap: "dataclass-fields", Contains: []string{"conf_id: int", `conf_name: str = "x"`}, NotContains: []string{"conf_id = int"}},
		check{Cap: "fn-doc-by-default", Contains: []string{"CONF_FN_DOC"}},
		check{Cap: "fn-doc-once", Flags: []string{"--implementation=1"}, Once: []string{"CONF_FN_DOC"}},
		check{Cap: "fn-doc-off", Flags: []string{"--implementation=1", "--docstrings=0"}, NotContains: []string{"CONF_FN_DOC"}})},
	{Lang: "typescript", File: "typescript/sample.ts", Checks: append(standard(markers{
		Public:    []string{"ConfWidget", "confField", "confPublic", "confOther"},
		Private:   []string{"confPrivate"},
		ExpandSym: "confPublic",
	}), check{Cap: "export-type-alias", Contains: []string{"export type ConfId = string"}},
		check{Cap: "decl-enum", Contains: []string{"export enum ConfColor {", "ConfRed", `ConfGreen = "green"`}},
		check{Cap: "decl-ambient-implicit", Contains: []string{"confAmbientImplicit(): void", "\ndeclare namespace ConfDeclared {\n", "confDeclaredFn(): void"}},
		check{Cap: "decl-namespace", Contains: []string{"\nexport namespace ConfSpace {\n", "confInSpace(): number"}},
		check{Cap: "declare-global", Contains: []string{"\ndeclare global {\n    interface ConfWindow {\n        property confApp: string\n    }\n}\n"}},
		check{Cap: "decl-ambient-module", Contains: []string{`declare module "conf-ambient" {`, "confAmbient(): void"}},
		check{Cap: "fn-return-type", Contains: []string{"confTopLevel(n: number): number"}},
		check{Cap: "const-type", Contains: []string{"export const confConst: number = 1"}},
		check{Cap: "hash-private-hidden", NotContains: []string{"confSecret"}},
		check{Cap: "hash-method-hidden", NotContains: []string{"confHashMethod"}},
		check{Cap: "hash-private-named", Flags: []string{"--private=1"}, Contains: []string{"#confSecret"}},
		check{Cap: "arrow-expression-body", Flags: []string{"--implementation=1"}, Contains: []string{"export const confArrow = (n: number) => n"}},
		check{Cap: "type-guard-return", Contains: []string{"confIsNum(x: unknown): x is number"}},
		check{Cap: "enum-computed-init", Contains: []string{"ConfShift = 1 << 2", "ConfNeg = -1"}},
		check{Cap: "import-forms", Contains: []string{
			"import ConfDefault, { confNamed as ConfAlias } from './conf-mod'",
			"import type { ConfOnlyType } from './conf-types'",
			"import * as confNs from './conf-ns'"}},
		check{Cap: "import-filter-alias", NotContains: []string{"ConfGoneAlias"}},
		check{Cap: "import-equals-alias", Contains: []string{"import ConfAliasUsed = confNs.ConfInner"},
			NotContains: []string{"ConfAliasGone"}},
		check{Cap: "import-equals-alias-unfiltered", Flags: []string{"--filter-imports=false"},
			Contains: []string{"import ConfAliasGone = confNs.ConfUnused"}},
		check{Cap: "export-as-namespace", Contains: []string{"export as namespace ConfLib"}},
		check{Cap: "export-value-shape", Contains: []string{
			"export = { confExportEqA: 'aaaaaaaaaaaaaaaaaaaa', confExportEqB: ..., confExportEqC: [...] }\n"},
			NotContains: []string{"'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb'"}},
		check{Cap: "export-value-implementation", Flags: []string{"--implementation=1"},
			Contains: []string{"export = {\n    confExportEqA: 'aaaaaaaaaaaaaaaaaaaa',\n"}},
		check{Cap: "const-value-placeholder", Contains: []string{
			"export const confHandlers = [...]\n",
			"export const confRoles = { confAdmin: \"admin\" } as const\n"}},
		check{Cap: "const-value-shape", Contains: []string{
			"export const confApi = { confKind: \"rest\" as const, confRetries: 3, confNote: ..., " +
				"confGet: (confUrl: string) => ..., confPut: (confUrl: string, confData: unknown) => ..., " +
				"confSave(confUser: string): void, confPaths: {...} }\n"},
			NotContains: []string{"confAgent"}},
		check{Cap: "const-value-joined", Contains: []string{
			"export const confPolicies = { confCanEdit: (confU: string) => true }\n",
			"export const confStore = confConfigure({ confReducer: confRoot })\n",
			"export const confCounter = { confInc() }\n",
			"export const confOnce = (() => {...})()\n"},
			NotContains: []string{"this.confN++ this.confSave()", "confA() confB()"}},
		check{Cap: "destructuring-declaration", Contains: []string{"export const { confDestA, confDestB } = confMakePair()\n"},
			NotContains: []string{"confDestHidden", "const  ="}},
		check{Cap: "destructuring-declaration-internal", Flags: []string{"--internal=1"},
			Contains: []string{"const { confDestHidden } = confMakePair()\n"}},
		check{Cap: "const-value-implementation", Flags: []string{"--implementation=1"}, Contains: []string{
			"export const confPolicies = {\n    confCanEdit: (confU: string) => true,\n}\n",
			"export const confStore = confConfigure({\n    confReducer: confRoot,\n})\n"}},
		check{Cap: "class-field-value", Contains: []string{
			"    public confOnEvent = (confEvent: string): void => {...}\n",
			"    public static confDefaults = { confA: 1 }\n",
			"    public confTable = [...]\n"},
			NotContains: []string{"confLogEvent"}},
		check{Cap: "class-field-implementation", Flags: []string{"--implementation=1"}, Contains: []string{
			"    public confOnEvent = (confEvent: string): void => {\n        confLogEvent(confEvent);\n    }\n",
			"    public static confDefaults = {\n        confA: 1,\n    }\n"}},
		check{Cap: "wrapper-call-long-object-argument", Contains: []string{`export const confCtor = confMake("ConfCtor", (confInst) => {}, {...})`}},
		check{Cap: "export-import-require", Contains: []string{"export import confReq = require('conf-req')"}},
		check{Cap: "import-names-with-dollar", Contains: []string{
			"import type { $ConfDollar } from './conf-dollar'", "import { confObs$ } from './conf-obs'"}},
		check{Cap: "import-used-above-later-import", Contains: []string{"import { ConfAbove } from './conf-above'",
			"    import ConfLateAlias = confNs.ConfLateInner"}},
		check{Cap: "import-alias-uses-namespace", Contains: []string{"import * as confGeo from './conf-geo'",
			"import ConfPoly = confGeo.ConfPoly"}},
		check{Cap: "template-content-not-import", Flags: []string{"--implementation=1"}, Contains: []string{
			"    export const confSnippet = `\nimport { confGone } from \"./conf-gone\";\n\n  confKept\n`\n"}},
		check{Cap: "import-alias-kept-unfiltered", Flags: []string{"--filter-imports=false"},
			Contains: []string{"import { confGone as ConfGoneAlias } from './conf-gone'"}},
		check{Cap: "reexport-forms", Contains: []string{
			"export * from './conf-all'",
			"export * as confAllNs from './conf-all-ns'",
			"export { confPicked, confOrig as ConfRenamed } from './conf-picked'",
			"export type { ConfReType } from './conf-retype'"}},
		check{Cap: "reexport-kept-without-imports", Flags: []string{"--imports=0"}, Contains: []string{"export * from './conf-all'"}},
		check{Cap: "export-list-makes-public", Contains: []string{"const confListed = 2", "export { confListed }", "export default confListed",
			"enum ConfListedEnum {", "export { ConfListedEnum }"},
			NotContains: []string{"export enum ConfListedEnum"}},
		check{Cap: "parameters-as-written", Contains: []string{
			"export function confParams({ confA, confB = 1 }: ConfOpts, [confX]: [number], confOpt?: string, confDef: number = 0, ...confRest: string[]): void",
			"public readonly confRo: number",
			"public constructor(confRo: number, confHid: string)"}},
		check{Cap: "multi-line-type-on-one-line", Contains: []string{"export function confMultiType(confM: { confK: string; }): void"}},
		check{Cap: "multi-line-literal-on-one-line", Contains: []string{"export function confTmplDefault(confT = `...`): void"}},
		check{Cap: "wrapper-const-signature", Contains: []string{
			"export const confWrapped = confWrap<string>((confP: string) => {...})\n",
			"export const confGeneric = async <T>(confV: T): Promise<T>",
			"export const confTypedArrow: ConfHandler = (confReq) => confReq\n"},
			NotContains: []string{"CONF_WRAPPED_BODY"}},
		check{Cap: "wrapper-const-implementation", Flags: []string{"--implementation=1"}, Contains: []string{
			"export const confWrapped = confWrap<string>((confP: string) => {",
			`return "CONF_WRAPPED_BODY";`,
			"export const confGeneric = async <T>(confV: T): Promise<T> => confV",
			"export const confTypedArrow: ConfHandler = (confReq) => confReq"}},
		check{Cap: "accessors-generators-type-defaults", Contains: []string{
			"export class ConfAccessors<T extends object = {}> {",
			"public get confSize(): number",
			"public set confSize(v: number)",
			"public async *confIter(): AsyncGenerator<T>",
			"export function* confGen(): Generator<number>"}},
		check{Cap: "expand-accessor-generator-by-name", Flags: []string{"--expand=confSize,confIter,confGen"}, Contains: []string{
			"public get confSize(): number { return 0; }",
			"public set confSize(v: number) {}",
			"public async *confIter(): AsyncGenerator<T> {}",
			"export function* confGen(): Generator<number> {}"}},
		check{Cap: "declaration-keyword", Contains: []string{
			"export let confLetArrow = (confL: number)",
			"export var confVarValue = 3"},
			NotContains: []string{"function confLetArrow"}},
		check{Cap: "member-markers-as-written", Contains: []string{
			"    property readonly confRoId: string",
			"    property confOptEmail?: string",
			"    property [confKey: string]: unknown",
			"    method confOptRun?(confA: number): void",
			"    public [confK: string]: any",
			"    public confOptName?: string"}},
		check{Cap: "heritage-as-written", Contains: []string{
			"export interface ConfBased extends ConfGenericBase<string>, confNs.ConfQualified<number> {",
			"export class ConfDerived extends confNs.ConfBaseClass<{ id: number }> implements ConfBased {"}},
		check{Cap: "body-indent", Flags: []string{"--implementation=1"},
			Contains: []string{"        const a = \"CONF_BODY_A\";\n        return a;\n    }\n"}})},
	{Lang: "javascript", File: "javascript/sample.js", Checks: append(standard(markers{
		Public:    []string{"ConfWidget", "confPublic", "confOther"},
		Private:   []string{"#confPrivate"},
		ExpandSym: "confPublic",
	}), check{Cap: "body-indent", Flags: []string{"--implementation=1"},
		Contains: []string{"        const a = \"CONF_BODY_A\";\n        return a;\n    }\n"}},
		check{Cap: "underscore-method-hidden", NotContains: []string{"_confUnderscore"}},
		check{Cap: "hash-method-hidden", NotContains: []string{"confHashMethod"}},
		check{Cap: "arrow-expression-body", Flags: []string{"--implementation=1"}, Contains: []string{"=> a + 1"}},
		check{Cap: "import-default-and-named", Flags: []string{"--filter-imports=false"},
			Contains: []string{"import ConfReact, { confHook as confUseHook } from 'conf-react'"}},
		check{Cap: "import-alias-used", Contains: []string{"import ConfReact, { confHook as confUseHook } from 'conf-react'"}},
		check{Cap: "wrapper-const-signature", Contains: []string{
			"export const confWrapped = confWrap((confP) => {...})\n",
			"export const confAsyncArrow = async (confU)"},
			NotContains: []string{"CONF_WRAPPED_BODY"}},
		check{Cap: "wrapper-const-implementation", Flags: []string{"--implementation=1"}, Contains: []string{
			"export const confWrapped = confWrap((confP) => {",
			`return "CONF_WRAPPED_BODY";`}},
		check{Cap: "export-keyword", Contains: []string{
			"export class ConfWidget {\n    confPublic()\n    confOther()\n}\n",
			"export function confWithHook(hook = confUseHook)",
			"export async function* confGen(n)",
			"export const confExported = 3"}},
		check{Cap: "reexport-forms", Contains: []string{
			"export * from './conf-all'",
			"export { confPicked as ConfRenamed } from './conf-picked'",
			"export { confArrow }",
			"export default ConfWidget"}},
		check{Cap: "declaration-keyword", Contains: []string{
			"export let confLetArrow = (confL)",
			"export var confVarValue = 3"},
			NotContains: []string{"function confLetArrow", "let confVarValue"}},
		check{Cap: "function-expression-constant", Contains: []string{
			"export const confFnExpr = function (confQ)",
			"export const confGenExpr = function* ()"},
			NotContains: []string{"confFnExpr = (confQ)"}},
		check{Cap: "generator-method-star", Contains: []string{
			"    *confGenMethod()",
			"    async *confAsyncGenMethod()"}},
		check{Cap: "expand-generator-by-name", Flags: []string{"--expand=confGenMethod"}, Contains: []string{
			"    *confGenMethod() {}"}},
		check{Cap: "jsx-keeps-react", Contains: []string{"import React from 'react'", "export function ConfJsxView()"}},
		check{Cap: "jsdoc-braced-type", Contains: []string{
			"export const confTypedMap: Map<string, Set<number>> = new Map()"}},
		check{Cap: "jsdoc-unclosed-brace-ends-at-next-tag", Contains: []string{
			"export function confJsdocOpen(confBroken, confFine: string) -> number"}},
		check{Cap: "const-value-placeholder", Contains: []string{
			"export const confShape = { confA: 1, confB: \"x\" }\n",
			"export const confJsMap = { confKey: 1, confRun(confArg) }\n"},
			NotContains: []string{"{ confA, confB }", "return confArg"}},
		check{Cap: "const-value-joined", Contains: []string{
			"export const confJsJoined = { confA: 1, confB: \"x\" }\n",
			"export const confJsGetter = { get confValue() }\n",
			"export const ConfJsKlass = class {...}\n",
			"export const confJsHandlers = { confClick: () => {...}, confView: (confS) => (confWrap(confS)) }\n"},
			NotContains: []string{"return this.confV", "confA = 1 confB = 2", "confDo() confLog()"}},
		check{Cap: "destructuring-declaration", Contains: []string{"export const { confDestA, confDestB } = confMakePair()\n"}},
		check{Cap: "const-value-shape", Contains: []string{
			"export const confJsApi = { confKind: \"rest\", confRetries: 3, confNote: ..., " +
				"confGet: confUrl => ..., confPut: (confUrl, confData) => ..., confSave(confUser), confPaths: {...} }\n"},
			NotContains: []string{"confAgent"}},
		check{Cap: "const-value-implementation", Flags: []string{"--implementation=1"}, Contains: []string{
			"export const confJsMap = {\n    confKey: 1, // a comment is not layout\n    confRun(confArg) { return confArg; },\n}\n"}},
		check{Cap: "class-field-value", Contains: []string{
			"    confOnEvent = (confEvent) => {...}\n",
			"    static confDefaults = { confA: 1 }\n"},
			NotContains: []string{"confLogEvent"}},
		check{Cap: "class-field-implementation", Flags: []string{"--implementation=1"}, Contains: []string{
			"    confOnEvent = (confEvent) => {\n        confLogEvent(confEvent);\n    }\n",
			"    static confDefaults = {\n        confA: 1,\n    }\n"}})},
	{Lang: "go", File: "go/sample.go", Checks: append(standard(markers{
		Public:    []string{"ConfWidget", "ConfField", "ConfPublic", "ConfOther"},
		Private:   []string{"confPrivate"},
		ExpandSym: "ConfPublic",
	}), check{Cap: "body-indent", Flags: []string{"--implementation=1"},
		Contains: []string{"\ta := \"CONF_BODY_A\"\n\treturn a\n}\n"}},
		// Go has no private level: --private=1 shows an unexported name as
		// --internal=1 does.
		check{Cap: "private-shows-unexported", Flags: []string{"--private=1"},
			Contains: []string{"func (w *ConfWidget) confPrivate() string\n", "\tconfSecret int\n"}},
		check{Cap: "private-only-unexported", Flags: []string{"--public=0", "--private=1"},
			Contains: []string{"confPrivate"}, NotContains: []string{"ConfPublic"}},
		check{Cap: "protected-hides-unexported", Flags: []string{"--protected=1"},
			NotContains: []string{"confPrivate", "confSecret"}},
		// The category flags follow the same rule: an unexported name goes
		// only when both private and internal are excluded.
		check{Cap: "exclude-internal-keeps-unexported", Flags: []string{"--exclude-items=internal"},
			Contains: []string{"confPrivate", "confSecret"}},
		check{Cap: "exclude-internal-private-hides-unexported", Flags: []string{"--exclude-items=internal,private"},
			Contains: []string{"ConfPublic"}, NotContains: []string{"confPrivate", "confSecret"}},
		check{Cap: "include-only-private-shows-unexported", Flags: []string{"--include-only=private,methods,fields"},
			Contains: []string{"func (w *ConfWidget) confPrivate() string\n", "\tconfSecret int\n"}, NotContains: []string{"ConfPublic"}},
		check{Cap: "tab-indent", Flags: []string{"--implementation=1", "--internal=1"},
			Contains:    []string{"type ConfWidget struct {\n\tConfField int\n}\n", "\n\t\"strings\"\n"},
			NotContains: []string{"    "}},
		check{Cap: "body-nested-statement", Flags: []string{"--implementation=1"}, Contains: []string{"CONF_BODY_D"}},
		check{Cap: "interface-embeds",
			Contains:    []string{"type ConfReadCloser interface {\n\tio.Reader\n\tio.Closer\n\tConfExtra() int\n}\n"},
			NotContains: []string{"io.Reader | io.Closer"}},
		check{Cap: "type-set-union", Contains: []string{"type ConfNumber interface {\n\t~int | ~int64\n}\n"}},
		check{Cap: "defined-type-vs-alias", Contains: []string{"type ConfID int\n", "type ConfName = string\n",
			"type ConfPair = struct {\n\tConfLeft int\n}\n", "type ConfRouter struct {\n"},
			NotContains: []string{"type ConfID = int"}},
		check{Cap: "func-types", Contains: []string{
			"type ConfHandler func(w io.Writer, n int) error\n",
			"\tConfStack []func(io.Writer) io.Writer\n",
			"func ConfMap(items []int, f func(int) (string, error), opts ...func(*ConfWidget)) []string\n"}},
		check{Cap: "member-comments-in-place", Flags: []string{"--comments=1"}, Contains: []string{
			"type ConfRecord struct {\n\t// CONF_FIELD_DOC\n\tConfNote string // CONF_FIELD_TRAILING\n}\n",
			"\tio.Closer\n\t// CONF_METHOD_DOC\n\tConfExtra() int // CONF_METHOD_TRAILING\n}\n"},
			NotContains: []string{"CONF_HIDDEN_FIELD_NOTE"}},
		check{Cap: "member-comments-hidden-by-default", NotContains: []string{"CONF_FIELD_DOC", "CONF_METHOD_TRAILING"}},
		// A struct tag prints as written (the structured formats:
		// TestGoStructTagInStructuredFormats).
		check{Cap: "struct-tags", Contains: []string{
			"type ConfTagged struct {\n\tConfJSON string `json:\"conf_json,omitempty\"`\n\tConfWidget `conf:\"embedded\"`\n}\n"}},
		check{Cap: "struct-tags-with-bodies", Flags: []string{"--implementation=1", "--internal=1"}, Contains: []string{
			"\tConfJSON string `json:\"conf_json,omitempty\"`\n"}},
		// An embedded element prints where it is written, with its comments.
		check{Cap: "embed-comments-in-place", Flags: []string{"--comments=1"}, Contains: []string{
			"type ConfLate interface {\n\tConfFirst()\n\t// CONF_EMBED_DOC\n\tio.Writer // CONF_EMBED_TRAILING\n}\n"}},
		check{Cap: "hidden-field-comment-shown", Flags: []string{"--comments=1", "--internal=1"},
			Contains: []string{"\tconfSecret int // CONF_HIDDEN_FIELD_NOTE\n}\n"}},
		// A comment in a function body is part of the body: it prints with
		// the body, once, and goes with a hidden function.
		check{Cap: "body-comments-in-body", Flags: []string{"--comments=1"},
			NotContains: []string{"CONF_BODY_NOTE", "CONF_HIDDEN_BODY_NOTE"}},
		check{Cap: "body-comment-printed-once", Flags: []string{"--comments=1", "--implementation=1"},
			Once: []string{"\t// CONF_BODY_NOTE\n"}, NotContains: []string{"CONF_HIDDEN_BODY_NOTE"}},
		check{Cap: "spec-comments-on-their-line", Flags: []string{"--comments=1"},
			Contains:    []string{"const (\n\tConfLimit = 10 // CONF_CONST_TRAILING\n)\n", "type ConfKind int // CONF_TYPE_TRAILING\n"},
			NotContains: []string{"CONF_HIDDEN_CONST_NOTE"}},
		// A const ( ... ) or var ( ... ) block prints as a block, a const
		// that repeats the spec before it inside it, never on its own.
		check{Cap: "const-group", Contains: []string{"\nconst (\n\tConfFirst = iota\n\tConfSecond\n)\n"},
			NotContains: []string{"const ConfSecond", "const ConfFirst"}},
		check{Cap: "const-group-comments-in-place", Flags: []string{"--comments=1", "--internal=1"}, Contains: []string{
			"\nconst (\n\tConfFirst = iota // CONF_IOTA_NOTE\n\tConfSecond\n)\n",
			"\n// CONF_GROUP_DOC\nconst (\n\t// CONF_GROUP_OPEN_NOTE\n\t_ ConfLevel = iota\n\t// CONF_SPEC_DOC\n\tConfLow\n\tConfHigh\n\t// CONF_GROUP_END\n)\n"}},
		// The first const left that repeats a hidden spec does not read as
		// repeating the spec printed before it: it takes the hidden spec's
		// type, as in go doc, and its value, unless that uses iota, which
		// counts the hidden specs too; then a comment says so.
		check{Cap: "const-group-hidden-spec-type", Contains: []string{
			"const (\n\t// CONF_SPEC_DOC\n\tConfLow ConfLevel // iota counts hidden specs\n\tConfHigh\n)\n"}},
		check{Cap: "const-group-hidden-spec-value", Contains: []string{
			"\nconst (\n\tConfKindA ConfLevel = iota\n\tConfKindC = 7\n\tConfKindE ConfLevel // iota counts hidden specs\n)\n"}},
		check{Cap: "const-group-hidden-spec-as-written", Flags: []string{"--internal=1"}, Contains: []string{
			"\nconst (\n\tConfKindA ConfLevel = iota\n\tconfKindB = 7\n\tConfKindC\n\tconfKindD ConfLevel = iota * 10\n\tConfKindE\n)\n",
			"\nconst (\n\tConfStepA = iota\n\tconfStepB\n\tConfStepC\n\tConfStepD\n)\n"}},
		// A hidden spec without values counts for iota too: the const left
		// after it that repeats iota is marked, though the spec it repeats
		// is printed (ConfStepC is 2, not 1)
		check{Cap: "const-group-hidden-implicit-spec-iota", Contains: []string{
			"\nconst (\n\tConfStepA = iota\n\tConfStepC // iota counts hidden specs\n\tConfStepD\n)\n"}},
		// Before a comment at the end of the line the note is a block
		// comment, so that the two read apart
		check{Cap: "const-group-hidden-spec-note-and-comment", Flags: []string{"--comments=1"}, Contains: []string{
			"\n\tConfStepC /* iota counts hidden specs */ // CONF_STEP_NOTE\n"}},
		// A const's own value using iota counts the hidden specs too: the
		// first such const left after them is marked and keeps its value
		// (ConfKB is 1024, not 1)
		check{Cap: "const-group-hidden-spec-own-iota", Contains: []string{
			"\nconst (\n\tConfKB ConfLevel = 1 << (10 * iota) // iota counts hidden specs\n\tConfMB\n)\n"}},
		check{Cap: "const-group-doc-with-hidden-first-spec", Contains: []string{"// CONF_GROUP_DOC\nconst (\n"},
			NotContains: []string{"CONF_GROUP_OPEN_NOTE"}},
		// The comment after "const (" on its line stays in the group with
		// its doc when the first spec, right below it, is hidden.
		check{Cap: "const-group-open-note-with-hidden-first-spec", Flags: []string{"--comments=1"}, Contains: []string{
			"\n// CONF_GROUP_DOC\nconst (\n\t// CONF_GROUP_OPEN_NOTE\n\t// CONF_SPEC_DOC\n\tConfLow ConfLevel // iota counts hidden specs\n"}},
		// A spec with several names prints on one line, as written; a
		// hidden name prints as _ in a const and in a var assigned from one
		// call, as go doc prints it, and is left out of any other var with
		// its own value.
		check{Cap: "multi-name-spec", Flags: []string{"--internal=1"}, Contains: []string{
			"\nvar ConfHead, confTail = confSplit()\n", "\nconst ConfX, ConfY = 1, 2\n",
			"\nconst confLo, ConfHi = 1, 9\n", "\nvar ConfWide, confTall int\n",
			"\nvar ConfKey, confSecret = \"conf-public\", \"CONF_SECRET_VALUE\"\n"}},
		check{Cap: "multi-name-var-hidden-name-and-value", Contains: []string{"\nvar ConfKey = \"conf-public\"\n"},
			NotContains: []string{"confSecret", "CONF_SECRET_VALUE"}},
		check{Cap: "multi-name-spec-comments", Flags: []string{"--internal=1", "--comments=1"}, Contains: []string{
			"\n// CONF_SPEC_HIDDEN_FIRST_DOC\nconst confLo, ConfHi = 1, 9\n", "\nvar ConfWide, confTall int // CONF_SPEC_HIDDEN_LAST_NOTE\n"}},
		check{Cap: "multi-name-spec-hidden-name", Contains: []string{
			"\nvar ConfHead, _ = confSplit()\n", "\nconst ConfX, ConfY = 1, 2\n",
			"\n// CONF_SPEC_HIDDEN_FIRST_DOC\nconst _, ConfHi = 1, 9\n", "\nvar ConfWide int\n"},
			NotContains: []string{"confTail", "confLo", "confTall", "\nvar ConfHead = confSplit()\n"}},
		// The comments of a spec stay with its names left, also when the
		// name they are written before is hidden.
		check{Cap: "multi-name-spec-hidden-name-comments", Flags: []string{"--comments=1"}, Contains: []string{
			"\n// CONF_SPEC_HIDDEN_FIRST_DOC\nconst _, ConfHi = 1, 9\n", "\nvar ConfWide int // CONF_SPEC_HIDDEN_LAST_NOTE\n"}},
		check{Cap: "spec-comments-hidden-by-default", NotContains: []string{"CONF_CONST_TRAILING", "CONF_TYPE_TRAILING"}},
		// A receiver without a name prints as written, its type alone
		check{Cap: "unnamed-receiver-as-written", Contains: []string{
			"\n// ConfZero has a receiver without a name.\nfunc (ConfKind) ConfZero() ConfKind\n"},
			NotContains: []string{"(receiver ConfKind)"}},
		// One blank line between declarations, a method's included, above
		// the doc; none between a doc and its declaration.
		check{Cap: "doc-on-its-declaration", Contains: []string{
			")\n\n// CONF_DOC_COMMENT\ntype ConfWidget struct {\n",
			"}\n\nfunc (w *ConfWidget) ConfPublic() string\n\nfunc (w *ConfWidget) ConfOther() string\n"}},
		check{Cap: "free-comment-set-off", Flags: []string{"--comments=1"},
			Contains: []string{")\n\n// CONF_LINE_COMMENT\n\n// CONF_DOC_COMMENT\ntype ConfWidget struct {\n"}},
		// strings is used only in confPrivate's body: the import filter
		// drops it in the public output, and its comments with it.
		check{Cap: "import-comments-in-block", Flags: []string{"--comments=1", "--implementation=1", "--internal=1"},
			Contains: []string{"import (\n\t\"io\" // CONF_IMPORT_TRAILING\n\t// CONF_IMPORT_DOC\n" +
				"\t\"strings\" // CONF_DROPPED_IMPORT_NOTE\n\t// CONF_IMPORT_END\n)\n"}},
		check{Cap: "dropped-import-comments-go", Flags: []string{"--comments=1"},
			Contains:    []string{"import (\n\t\"io\" // CONF_IMPORT_TRAILING\n\t// CONF_IMPORT_END\n)\n"},
			NotContains: []string{"CONF_IMPORT_DOC", "CONF_DROPPED_IMPORT_NOTE"}},
		// A comment inside a declaration prints with it: a signature that
		// holds one prints as written, one in a value printed as {...}
		// under the declaration; it goes with a hidden declaration.
		check{Cap: "signature-comments-as-written", Flags: []string{"--comments=1"},
			Contains: []string{"// ConfOpen has a commented parameter.\nfunc ConfOpen(\n\tpath string, // CONF_PARAM_NOTE\n) error\n"}},
		check{Cap: "value-comments-under-declaration", Flags: []string{"--comments=1"},
			Contains:    []string{"// ConfTable is a commented table.\nvar ConfTable = map[string]int{...}\n\t// CONF_VALUE_NOTE\n"},
			NotContains: []string{"CONF_HIDDEN_VALUE_NOTE"}},
		check{Cap: "declaration-comments-hidden-by-default",
			Contains:    []string{"func ConfOpen(path string) error\n", "var ConfTable = map[string]int{...}\n"},
			NotContains: []string{"CONF_PARAM_NOTE", "CONF_VALUE_NOTE"}},
		// The comment at the end of a one-line function's line prints
		// there, and goes with a hidden function.
		check{Cap: "func-line-comment-on-its-line", Flags: []string{"--comments=1"},
			Contains:    []string{"\nfunc ConfQuick() int // CONF_FUNC_TRAILING\n"},
			NotContains: []string{"CONF_HIDDEN_FUNC_NOTE"}},
		check{Cap: "func-line-comment-after-body", Flags: []string{"--comments=1", "--implementation=1"},
			Contains: []string{"\nfunc ConfQuick() int { return 1 } // CONF_FUNC_TRAILING\n"}},
		// Only confPrivate, confSecret, confHiddenMax and confHiddenQuick
		// print, and none names io or strings: the import filter drops
		// both, and the block with them.
		check{Cap: "no-empty-import-block", Flags: []string{"--public=0", "--internal=1"},
			Contains: []string{"package conf\n\n// CONF_PRIVATE_DOC\n"}, NotContains: []string{"import"}},
		// A free comment before the imports (not their declaration's doc)
		// keeps its blank line and stays when the block goes.
		check{Cap: "free-comment-before-imports", Flags: []string{"--comments=1"},
			Contains: []string{"package conf\n\n// CONF_FILE_NOTE\n\nimport (\n"}},
		check{Cap: "free-comment-outlives-import-block", Flags: []string{"--comments=1", "--public=0", "--internal=1"},
			Contains: []string{"package conf\n\n// CONF_FILE_NOTE\n\n// CONF_LINE_COMMENT\n"}, NotContains: []string{"import"}})},
	{Lang: "rust", File: "rust/sample.rs", Checks: append(standard(markers{
		Public:    []string{"ConfWidget", "conf_field", "conf_public", "conf_other"},
		Private:   []string{"conf_private"},
		ExpandSym: "conf_public",
	}), check{Cap: "body-signature-once", Flags: []string{"--implementation=1"}, Once: []string{"fn conf_public"}},
		check{Cap: "body-indent", Flags: []string{"--implementation=1"},
			Contains: []string{"        let a = \"CONF_BODY_A\";\n        a\n    }\n"}},
		check{Cap: "one-line-body", Flags: []string{"--implementation=1"}, Contains: []string{"conf_quick(&self) -> i32 { 1 }"}},
		check{Cap: "const-case", Contains: []string{"conf_max"}, NotContains: []string{"CONF_MAX"}},
		check{Cap: "trait-impl-body", Flags: []string{"--expand=conf_area"}, Contains: []string{"CONF_BODY_C"}},
		check{Cap: "one-line-enum", Contains: []string{"ConfRed", "ConfGreen"}},
		check{Cap: "private-type-impls-hidden", NotContains: []string{"ConfHidden", "conf_hidden_method", "CONF_HIDDEN_IMPL_DOC", "ConfCrate"}},
		check{Cap: "private-type-impls-with-private", Flags: []string{"--private=1"},
			Contains:    []string{"/// CONF_HIDDEN_IMPL_DOC\nimpl<'a> ConfHidden<'a> {", "impl ConfShape for ConfHidden<'_> {"},
			NotContains: []string{"ConfCrate"}},
		check{Cap: "crate-type-impls-with-internal", Flags: []string{"--internal=1"},
			Contains: []string{"impl ConfCrate {\n    pub fn conf_crate_method(&self)\n}"}, NotContains: []string{"ConfHidden"}},
		// The private ConfImported of conf_tests is another type than the
		// imported one, and the pub use makes conf_engine's ConfEngine public.
		check{Cap: "same-name-in-private-module",
			Contains: []string{"impl ConfImported {\n    pub fn conf_imported_method(&self)\n}"}},
		check{Cap: "reexported-type-impls",
			Contains: []string{"impl ConfEngine {\n    pub fn conf_engine_start(&self)\n}"}},
		check{Cap: "body-starts-after-brace",
			Contains: []string{"impl ConfWidget {\n    pub fn conf_public(&self)", "pub trait ConfShape {\n    fn conf_area(&self) -> i32;"}},
		// A provided trait method ends with "{ ... }", a required one with
		// ";"; a method of a trait impl or an inherent impl ends with neither.
		check{Cap: "trait-provided-method",
			Contains: []string{"    fn conf_area(&self) -> i32;\n\n    fn conf_perimeter(&self) -> i32 { ... }\n}",
				"impl ConfShape for ConfWidget {\n    fn conf_area(&self) -> i32\n}",
				"    pub fn conf_quick(&self) -> i32\n"},
			NotContains: []string{"CONF_BODY_D"}},
		check{Cap: "trait-provided-method-body", Flags: []string{"--implementation=1"},
			Contains:    []string{"    fn conf_perimeter(&self) -> i32 {\n        let d = \"CONF_BODY_D\";\n        4\n    }\n"},
			NotContains: []string{"{ ... }"}})},
	{Lang: "swift", File: "swift/sample.swift", Checks: append(standard(markers{
		Public:    []string{"ConfWidget", "confField", "confPublic", "confOther"},
		Private:   []string{"confPrivate"},
		ExpandSym: "confPublic",
	}), check{Cap: "body-indent", Flags: []string{"--implementation=1"},
		Contains: []string{"        let a = \"CONF_BODY_A\"\n        return a\n    }\n"}},
		check{Cap: "struct-and-default", Contains: []string{"public struct ConfPoint", "confX: Int = 0"}, NotContains: []string{"= = 0"}})},
	{Lang: "ruby", File: "ruby/sample.rb", Checks: append(standard(markers{
		Public:    []string{"ConfWidget", "conf_public", "conf_other"},
		Private:   []string{"conf_private"},
		ExpandSym: "conf_public",
	}), check{Cap: "body-indent", Flags: []string{"--implementation=1"},
		Contains: []string{"        a = \"CONF_BODY_A\"\n        a\n"}},
		check{Cap: "require-kept", Flags: []string{"--filter-imports=false"}, Contains: []string{"json"}},
		check{Cap: "attr-reader", Contains: []string{"conf_name"}},
		check{Cap: "splat-param", Contains: []string{"conf_splat(*conf_args)"}},
		check{Cap: "include-kept", Contains: []string{"Comparable"}})},
	{Lang: "java", File: "java/ConfWidget.java", Checks: append(standard(markers{
		Public:    []string{"ConfWidget", "confField", "confPublic", "confOther"},
		Private:   []string{"confPrivate"},
		ExpandSym: "confPublic",
	}), check{Cap: "throws-kept", Contains: []string{"confThrows() throws java.io.IOException"}},
		check{Cap: "body-indent", Flags: []string{"--implementation=1"},
			Contains: []string{"        String a = \"CONF_BODY_A\";\n        return a;\n"}},
		check{Cap: "public-off-keeps-private-enum-constants", Flags: []string{"--public=0", "--private=1"},
			Contains: []string{"package com.example.conf", "CONF_RED", "CONF_GREEN"}, NotContains: []string{"confField"}})},
	{Lang: "csharp", File: "csharp/ConfWidget.cs", Checks: append(standard(markers{
		Public:    []string{"ConfWidget", "ConfField", "ConfPublic", "ConfOther"},
		Private:   []string{"ConfPrivate"},
		ExpandSym: "ConfPublic",
	}), check{Cap: "compound-hidden-by-default", NotContains: []string{"ConfProtInt", "ConfPrivProt"}},
		check{Cap: "compound-with-protected", Flags: []string{"--protected=1"},
			Contains: []string{"protected internal string ConfProtInt", "private protected string ConfPrivProt"}},
		check{Cap: "compound-with-internal", Flags: []string{"--internal=1"},
			Contains: []string{"protected internal string ConfProtInt"}, NotContains: []string{"ConfPrivProt"}},
		check{Cap: "compound-with-private", Flags: []string{"--private=1"},
			Contains: []string{"private protected string ConfPrivProt", "ConfPrivate"}, NotContains: []string{"ConfProtInt"}},
		check{Cap: "enum-members", Contains: []string{"ConfRed,", "ConfGreen = 2"}, NotContains: []string{"static const"}})},
	{Lang: "kotlin", File: "kotlin/ConfWidget.kt", Checks: append(standard(markers{
		Public:    []string{"ConfWidget", "confField", "confPublic", "confOther"},
		Private:   []string{"confPrivate"},
		ExpandSym: "confPublic",
	}), check{Cap: "body-indent", Flags: []string{"--implementation=1"},
		Contains: []string{"        val a = \"CONF_BODY_A\"\n        return a\n    }\n"}})},
	{Lang: "cpp", File: "cpp/sample.cpp", Checks: append(standard(markers{
		Public:    []string{"ConfWidget", "confField", "confPublic", "confOther"},
		Private:   []string{"confPrivate"},
		ExpandSym: "confPublic",
	}), check{Cap: "body-indent", Flags: []string{"--implementation=1"},
		Contains: []string{"        std::string a = \"CONF_BODY_A\";\n        return a;\n    }\n"}},
		check{Cap: "out-of-class-def", Contains: []string{"ConfWidget::confOut()"}, NotContains: []string{"std::string ();"}},
		check{Cap: "out-of-class-private-hidden", Contains: []string{"ConfInner::confInnerOpen()"}, NotContains: []string{"confHiddenOut", "confNsSecret"}},
		check{Cap: "out-of-class-expand", Flags: []string{"--expand=confOut"}, Contains: []string{"CONF_BODY_C"}, NotContains: []string{"CONF_BODY_A"}})},
	{Lang: "php", File: "php/sample.php", Checks: append(standard(markers{
		Public:    []string{"ConfWidget", "confField", "confPublic", "confOther"},
		Private:   []string{"confPrivate"},
		ExpandSym: "confPublic",
	}), check{Cap: "body-indent", Flags: []string{"--implementation=1"},
		Contains: []string{"        $a = \"CONF_BODY_A\";\n        return $a;\n"}},
		// A use statement prints as written, and the import filter keeps it
		// while its name (the alias, else the last segment) is in the output.
		check{Cap: "use-as-written", Contains: []string{
			"use Conf\\Base\\ConfBase as ConfAliasBase;\n",
			"use Conf\\Contracts\\{ConfShown as ConfAliasShown, ConfUnusedMember};\n",
			"class ConfWidget extends ConfAliasBase implements ConfAliasShown {\n    use ConfTrait;\n"}},
		// The keyword of a statement with several clauses applies to each.
		check{Cap: "use-function-const", Flags: []string{"--implementation=1"}, Contains: []string{
			"use function Conf\\Helpers\\conf_helper;\nuse function Conf\\Helpers\\conf_other as confOtherFn;\n",
			"use const Conf\\Helpers\\CONF_LIMIT;\nuse const Conf\\Helpers\\CONF_MAX;\n"}},
		// Parameters and return types print as written.
		check{Cap: "signature-as-written", Contains: []string{
			"    public static confMake(int ...$confIds): static\n",
			"    public &confRef(array &$confArr): array\n",
			"    public confNever(): never\n",
			"conf_dnf((ConfA&ConfB)|null $confDnf): (ConfA&ConfB)|null\n"}},
		// An enum's members print inside it, with or without a constant, and
		// its header keeps attributes and implements.
		check{Cap: "enum-members", Contains: []string{
			"#[ConfMarker]\nenum ConfStatus: string implements ConfAliasShown {\n    use ConfTrait;\n    case ConfActive = 'active';\n" +
				"    public const CONF_DEFAULT = self::ConfActive;\n    public confLabel(): string\n}\n",
			"enum ConfPure {\n    case ConfOne;\n    public confPure(): int\n}\n"}},
		// A class named like a cast type before `::` in an argument list
		// parses (tree-sitter-php v0.25.1 made it an ERROR).
		check{Cap: "cast-named-class", Contains: []string{
			"use Conf\\Types\\Integer;\n",
			"#[ConfCast(Integer::class)]\nfinal class ConfDto {\n    public confCast(): int\n}\n"}},
		// A constant keeps its visibility, in a class and in an enum, and its
		// type.
		check{Cap: "const-visibility", NotContains: []string{"CONF_SECRET", "CONF_ENUM_SECRET"},
			Contains: []string{"    public const int CONF_TYPED = 2;\n"}},
		check{Cap: "const-visibility-private", Flags: []string{"--private=1"}, Contains: []string{
			"    private const CONF_SECRET = 1;\n", "    private const CONF_ENUM_SECRET = 'x';\n"}},
		// Magic methods print like any other method, by their visibility.
		check{Cap: "magic-methods", Contains: []string{
			"    public __call($confMethod, $confArgs)\n",
			"    public static __callStatic($confMethod, $confArgs)\n",
			"    public __get($confKey)\n"}},
		// Interface constants, class-level readonly, final constants and a
		// trait use with a conflict-resolution block print as written.
		check{Cap: "interface-readonly-final-trait-block", Contains: []string{
			"interface ConfShape {\n    public const CONF_UNIT = 'cm';\n    public confArea(): float\n}\n",
			"readonly final class ConfPoint {\n    final public const CONF_FINAL = 1;\n}\n",
			"class ConfTraitUser {\n    use ConfTraitA, ConfTraitB { confGreet as protected confTraitGreet; ConfTraitA::confX insteadof ConfTraitB; }\n}\n"}},
		// A docblock tag gives only its type to the signature, never its
		// description.
		check{Cap: "phpdoc-type-only", Contains: []string{
			"    public array<int, string> $confNames;\n",
			"    public confDescribed(array<string, int> $confMap): string\n"}},
		// A union of generics prints as written, never cut into
		// `int>|list<string[]`.
		check{Cap: "phpdoc-generic-union", Contains: []string{
			"    public confUnion(): array<int>|list<string>\n"}},
		// A type joined with spaces stays whole: `static | $this` and a
		// callable with ` : ` before its return type.
		check{Cap: "phpdoc-spaced-join", Contains: []string{
			"    public confSpaced(callable(int) : void $confCb): static | $this\n"}},
		// The name-first @var gives the type after the name.
		check{Cap: "phpdoc-var-name-first", Contains: []string{
			"    public ConfLegacy $confLegacy;\n"}},
		// A word after the name that does not read as a type is the
		// description: no type.
		check{Cap: "phpdoc-var-name-first-description", Contains: []string{
			"    public $confLegacyDesc;\n"}},
		// `array< int >` prints as `int[]`, not ` int []`.
		check{Cap: "phpdoc-spaced-array-generic", Contains: []string{
			"    public int[] $confSpacedIds;\n"}},
		// An array of a union keeps the union together: `(string|int)[]`,
		// never `string|int[]`.
		check{Cap: "phpdoc-array-of-union", Contains: []string{
			"    public (string|int)[] $confMixedKeys;\n"}},
		// An array of callables with a return type keeps the callable
		// together: `(callable(): int)[]`, never `callable(): int[]`.
		check{Cap: "phpdoc-array-of-callable", Contains: []string{
			"    public (callable(): int)[] $confHandlers;\n"}},
		// A private constructor without parameters prints with --private=1
		// (the class is not instantiable from outside); a public one never.
		check{Cap: "private-empty-constructor", Flags: []string{"--private=1"}, Contains: []string{
			"final class ConfSingleton {\n    private __construct()\n    public static confInstance(): self\n}\n",
			"class ConfOpen {\n    public confOpen(): void\n}\n"}},
		check{Cap: "private-empty-constructor-hidden", Contains: []string{
			"final class ConfSingleton {\n    public static confInstance(): self\n}\n"}},
		// A top-level constant ends with `;`, as a class constant does.
		check{Cap: "top-level-const", Contains: []string{"\nconst CONF_TOP = 1;\nconst CONF_TOP_NAME = 'top';\n"}})},
}
