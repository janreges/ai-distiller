package importfilter

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPythonFilter(t *testing.T) {
	filter := NewPythonFilter()

	tests := []struct {
		name     string
		code     string
		expected []string // Expected removed imports
	}{
		{
			name: "simple imports with usage",
			code: `<file path="test.py">
import os
import sys
import json

class DataProcessor:
    def process(self, data):
        return json.dumps(data)
</file>`,
			expected: []string{"import os", "import sys"},
		},
		{
			name: "from imports with aliases",
			code: `<file path="test.py">
from typing import List, Dict, Optional
from collections import defaultdict
import numpy as np

def analyze(items: List[str]) -> Dict[str, int]:
    result = defaultdict(int)
    for item in items:
        result[item] += 1
    return dict(result)
</file>`,
			expected: []string{"import numpy as np"},
		},
		{
			name: "wildcard imports",
			code: `<file path="test.py">
from os import *
from sys import path

print(path)
</file>`,
			expected: []string{}, // Wildcard imports are kept
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			filtered, removed, err := filter.FilterUnusedImports(tt.code, 0)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			// Check that expected imports were removed
			for _, exp := range tt.expected {
				found := false
				for _, rem := range removed {
					if strings.TrimSpace(rem) == exp {
						found = true
						break
					}
				}
				if !found {
					t.Errorf("expected import %q to be removed, but it wasn't", exp)
				}
			}

			// Check that removed imports are not in the output
			for _, rem := range removed {
				if strings.Contains(filtered, rem) {
					t.Errorf("removed import %q still appears in output", rem)
				}
			}
		})
	}
}

func TestJavaScriptFilter(t *testing.T) {
	filter := NewJavaScriptFilter()

	tests := []struct {
		name     string
		code     string
		expected []string // Expected removed imports
	}{
		{
			name: "ES6 imports",
			code: `<file path="app.js">
import React from 'react'
import { useState, useEffect } from 'react'
import axios from 'axios'

function App() {
    const [data, setData] = useState([])
    
    useEffect(() => {
        console.log('mounted')
    }, [])
    
    return <div>{data.length}</div>
}
</file>`,
			expected: []string{"import React from 'react'", "import axios from 'axios'"},
		},
		{
			name: "namespace imports",
			code: `<file path="utils.js">
import * as fs from 'fs'
import * as path from 'path'
import { debounce } from 'lodash'

export const readFile = (file) => {
    return fs.readFileSync(path.join(__dirname, file))
}
</file>`,
			expected: []string{"import { debounce } from 'lodash'"},
		},
		{
			name: "side-effect imports",
			code: `<file path="index.js">
import './polyfills'
import 'reflect-metadata'
import express from 'express'

const app = express()
</file>`,
			expected: []string{}, // Side-effect imports are kept
		},
	}
	// The forms the JavaScript and TypeScript formatters print.
	forms := []struct {
		name string
		line string
		uses string // a printed line that uses the import; "" for none
	}{
		{"default", "import D from './d'", "function f(d: D)"},
		{"named", "import { A } from './a'", "function f(a: A)"},
		{"alias", "import { B as C } from './b'", "function f(c: C)"},
		{"alias, original name only", "import { B as C } from './b'", ""},
		{"default and named, default used", "import React, { useState } from 'react'", "class K extends React.Component"},
		{"default and named, named used", "import React, { useState } from 'react'", "const s = useState"},
		{"default and namespace", "import H, * as I from './h'", "function f(i: I.T)"},
		{"namespace", "import * as z from 'zod'", "function f(x: z.infer)"},
		{"type import", "import type { Foo } from './foo'", "function f(x: Foo)"},
		{"type default import", "import type Def from './def'", "function f(x: Def)"},
		{"inline type", "import { type T, V } from './x'", "function f(t: T)"},
		{"default as", "import { A, default as B } from './m'", "function f(b: B)"},
		{"import equals require", "import F = require('f')", "function f(x: F)"},
		{"import alias", "import G = ns.Inner.H", "function f(x: G)"},
		{"import alias, unused", "import G = ns.Inner.H", ""},
		{"require", "const fs = require('fs')", "function f(x = fs)"},
		{"require, unused", "const fs = require('fs')", ""},
		{"require with a type", "const x: Foo = require('m')", "function f(a = x)"},
		{"require with a type, unused", "const x: Foo = require('m')", ""},
	}
	for _, form := range forms {
		// B, the original name of the alias C, occurs in every file.
		code := "<file path=\"x.ts\">\n" + form.line + "\n" + form.uses + "\nfunction B()\n</file>"
		_, removed, err := filter.FilterUnusedImports(code, 0)
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", form.name, err)
		}
		wantRemoved := form.uses == ""
		if gotRemoved := len(removed) == 1; gotRemoved != wantRemoved {
			t.Errorf("%s: %q removed=%v, want %v", form.name, form.line, gotRemoved, wantRemoved)
		}
	}
	// A re-export is never an import to remove, even when nothing uses its names.
	reexports := "<file path=\"x.ts\">\nimport { used } from './u'\nexport * from './a'\nexport { x, y as z } from './c'\nexport type { T } from './t'\nexport default used\nexport import E = ns.E\nexport as namespace Lib\n</file>"
	if filtered, removed, _ := filter.FilterUnusedImports(reexports, 0); len(removed) != 0 || filtered != reexports {
		t.Errorf("re-exports changed: removed %v", removed)
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			filtered, removed, err := filter.FilterUnusedImports(tt.code, 0)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			// Check that expected imports were removed
			for _, exp := range tt.expected {
				found := false
				for _, rem := range removed {
					if strings.TrimSpace(rem) == exp {
						found = true
						break
					}
				}
				if !found {
					t.Errorf("expected import %q to be removed, but it wasn't", exp)
				}
			}

			// Check that removed imports are not in the output
			for _, rem := range removed {
				if strings.Contains(filtered, rem) {
					t.Errorf("removed import %q still appears in output", rem)
				}
			}
		})
	}
}

// A destructured require stays when the printed text uses a name its
// pattern binds, as esutil.BoundNames reads it (review M2: a default value,
// a rest element, a nested or an array pattern lost the line); a pattern the
// filter cannot read stays.
func TestJavaScriptFilterDestructuredRequire(t *testing.T) {
	filter := NewJavaScriptFilter()
	for _, tc := range []struct {
		line, uses string
		removed    bool
	}{
		{"const { readFile = null, ...fsRest } = require('fs')", "function f(x = readFile)", false},
		{"const { readFile = null, ...fsRest } = require('fs')", "function f(x = fsRest)", false},
		{"const { readFile = null, ...fsRest } = require('fs')", "function f(x = other)", true},
		{"const { join: joinPath, sep } = require('path')", "function f(x = joinPath)", false},
		{"const { join: joinPath } = require('path')", "function join()", true},
		{"const { a: { deep } } = require('deep')", "function f(x = deep)", false},
		{"const { a: { deep } } = require('deep')", "function a()", true},
		{"const [first] = require('arr')", "function f(x = first)", false},
		{"const [, second, ...others] = require('arr')", "function f(x = others)", false},
		{"const [, second, ...others] = require('arr')", "function f(x = other)", true},
		{"const { 'quoted-key': q, [k]: c, 0: z } = require('m')", "function f(x = c)", false},
		{"const { a = { b: [1, 2] }, s = 'x,}' } = require('m')", "function f(x = s)", false},
		{"const { a }: Mod = require('m')", "function f(x = a)", false},
		// Not readable: stays.
		{"const { a = new Map<string, number>() } = require('m')", "function f()", false},
		{"const {} = require('m')", "function f()", false},
	} {
		code := "<file path=\"x.js\">\n" + tc.line + "\n" + tc.uses + "\n</file>"
		_, removed, err := filter.FilterUnusedImports(code, 0)
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", tc.line, err)
		}
		if got := len(removed) == 1; got != tc.removed {
			t.Errorf("%q with %q: removed=%v, want %v", tc.line, tc.uses, got, tc.removed)
		}
	}
}

func TestJSBoundNames(t *testing.T) {
	for target, want := range map[string]string{
		"fs":                                    "fs",
		"x: Foo":                                "x",
		"x: Record<string, { a: number }>":      "x",
		"{ a, b: c, d = null, ...rest }":        "a c d rest",
		"{ a: { deep }, e: [first, , second] }": "deep first second",
		"[first, ...others]":                    "first others",
		"[, , third = () => 1]":                 "third",
		"{ $el, _x, café }":                     "$el _x café",
		"{ a }: Foo":                            "a",
	} {
		names, ok := jsBoundNames(target)
		if !ok || strings.Join(names, " ") != want {
			t.Errorf("jsBoundNames(%q) = %v, %v; want %q", target, names, ok, want)
		}
	}
	for _, target := range []string{"", "{}", "[]", "{ a", "{ a = }", "{ 'k' }", "[a b]", "{ a } b", "1x"} {
		if names, ok := jsBoundNames(target); ok {
			t.Errorf("jsBoundNames(%q) = %v, want not readable", target, names)
		}
	}
}

func TestGoFilterRemovesEmptiedImportBlock(t *testing.T) {
	filter := NewGoFilter()
	run := func(code string) string {
		t.Helper()
		out, _, err := filter.FilterUnusedImports(code, 0)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		return out
	}

	// No import is left: the block goes whole, with its comment and the
	// blank line above it.
	code := "<file path=\"a.go\">\npackage user\n\nimport (\n\t\"fmt\"\n// for errors\n\tm \"math\"\n)\n\n" +
		"// User doc\n\ntype User struct {\n\tID string\n}\n</file>"
	want := "<file path=\"a.go\">\npackage user\n\n// User doc\n\ntype User struct {\n\tID string\n}\n</file>"
	if got := run(code); got != want {
		t.Errorf("emptied block:\ngot:\n%s\nwant:\n%s", got, want)
	}

	// One import is still used: the block stays with it.
	code = "<file path=\"a.go\">\npackage user\n\nimport (\n\t\"fmt\"\n\t\"io\"\n)\n\ntype R struct {\n\tr io.Reader\n}\n</file>"
	want = "<file path=\"a.go\">\npackage user\n\nimport (\n\t\"io\"\n)\n\ntype R struct {\n\tr io.Reader\n}\n</file>"
	if got := run(code); got != want {
		t.Errorf("block with a used import:\ngot:\n%s\nwant:\n%s", got, want)
	}

	// A blank import is always kept, and so is its block.
	code = "<file path=\"a.go\">\npackage user\n\nimport (\n\t\"fmt\"\n\t_ \"embed\"\n)\n\ntype T struct{}\n</file>"
	want = "<file path=\"a.go\">\npackage user\n\nimport (\n\t_ \"embed\"\n)\n\ntype T struct{}\n</file>"
	if got := run(code); got != want {
		t.Errorf("block with a blank import:\ngot:\n%s\nwant:\n%s", got, want)
	}

	// A ")" in a comment inside the block does not end it.
	code = "<file path=\"a.go\">\npackage user\n\nimport (\n\t\"fmt\"\n\t// os (files)\n\t\"os\"\n)\n\nfunc F(f *os.File)\n</file>"
	want = "<file path=\"a.go\">\npackage user\n\nimport (\n\t// os (files)\n\t\"os\"\n)\n\nfunc F(f *os.File)\n</file>"
	if got := run(code); got != want {
		t.Errorf("comment with a parenthesis:\ngot:\n%s\nwant:\n%s", got, want)
	}

	// A dot import is always kept: its names are used unqualified (Pi).
	code = "<file path=\"a.go\">\npackage p\n\nimport (\n\t. \"math\"\n\t\"fmt\"\n)\n\nconst Tau = 2 * Pi\n</file>"
	want = "<file path=\"a.go\">\npackage p\n\nimport (\n\t. \"math\"\n)\n\nconst Tau = 2 * Pi\n</file>"
	if got := run(code); got != want {
		t.Errorf("block with a dot import:\ngot:\n%s\nwant:\n%s", got, want)
	}

	// A line the filter cannot read (an alias with a letter outside ASCII)
	// stays, and so does its block.
	code = "<file path=\"a.go\">\npackage p\n\nimport (\n\tü \"example.com/u\"\n\t\"fmt\"\n)\n\nvar X = ü.New()\n</file>"
	want = "<file path=\"a.go\">\npackage p\n\nimport (\n\tü \"example.com/u\"\n)\n\nvar X = ü.New()\n</file>"
	if got := run(code); got != want {
		t.Errorf("block with an unread line:\ngot:\n%s\nwant:\n%s", got, want)
	}
}

func TestGoFilterRemovesTheCommentsOfARemovedImport(t *testing.T) {
	filter := NewGoFilter()
	run := func(code string) string {
		t.Helper()
		out, _, err := filter.FilterUnusedImports(code, 0)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		return out
	}

	// The comment at the end of a removed import's line and the comment
	// lines directly above it go with it; those of a kept import stay.
	code := "<file path=\"a.go\">\npackage p\n\nimport (\n\t// Standard library\n\t// (printing)\n\t\"fmt\" // fmt\n" +
		"\t// files\n\t\"os\" // os\n)\n\nfunc F(f *os.File)\n</file>"
	want := "<file path=\"a.go\">\npackage p\n\nimport (\n\t// files\n\t\"os\" // os\n)\n\nfunc F(f *os.File)\n</file>"
	if got := run(code); got != want {
		t.Errorf("removed import:\ngot:\n%s\nwant:\n%s", got, want)
	}

	// A block that goes whole takes the comment lines directly above it.
	code = "<file path=\"a.go\">\npackage p\n\n// Imports.\nimport (\n\t\"fmt\" // fmt\n)\n\nfunc F()\n</file>"
	want = "<file path=\"a.go\">\npackage p\n\nfunc F()\n</file>"
	if got := run(code); got != want {
		t.Errorf("removed block:\ngot:\n%s\nwant:\n%s", got, want)
	}
}

func TestGoFilter(t *testing.T) {
	filter := NewGoFilter()

	tests := []struct {
		name     string
		code     string
		expected []string // Expected removed imports
	}{
		{
			name: "standard imports",
			code: `<file path="main.go">
package main

import (
    "fmt"
    "os"
    "strings"
)

func main() {
    fmt.Println(strings.ToUpper("hello"))
}
</file>`,
			expected: []string{`"os"`},
		},
		{
			name: "aliased imports",
			code: `<file path="server.go">
package main

import (
    "net/http"
    mux "github.com/gorilla/mux"
    _ "github.com/lib/pq"
)

func main() {
    r := mux.NewRouter()
    http.ListenAndServe(":8080", r)
}
</file>`,
			expected: []string{}, // Blank import is kept
		},
		{
			name: "unused aliased import",
			code: `<file path="utils.go">
package utils

import (
    j "encoding/json"
    "fmt"
)

func Debug(v interface{}) {
    fmt.Printf("%+v\n", v)
}
</file>`,
			expected: []string{`j "encoding/json"`},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			filtered, removed, err := filter.FilterUnusedImports(tt.code, 0)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			// Check that expected imports were removed
			for _, exp := range tt.expected {
				found := false
				for _, rem := range removed {
					if strings.Contains(strings.TrimSpace(rem), exp) {
						found = true
						break
					}
				}
				if !found {
					t.Errorf("expected import %q to be removed, but it wasn't", exp)
				}
			}

			// Check that removed imports are not in the output
			for _, rem := range removed {
				if strings.Contains(filtered, rem) {
					t.Errorf("removed import %q still appears in output", rem)
				}
			}
		})
	}
}

// A word in a comment is no use of a Go import, wherever the comment is,
// while a word in a string, rune or raw string still is one, and a comment
// marker inside such a literal hides no use after it.
func TestGoFilterIgnoresComments(t *testing.T) {
	removedOf := func(code string) []string {
		t.Helper()
		filtered, removed, err := NewGoFilter().FilterUnusedImports(code, 0)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		for _, rem := range removed {
			if strings.Contains(filtered, rem) {
				t.Errorf("removed import %q still appears in output", rem)
			}
		}
		var names []string
		for _, rem := range removed {
			names = append(names, strings.TrimSpace(rem))
		}
		return names
	}
	both := []string{`import "a"`, `import "strings"`}
	onlyA := []string{`import "a"`}
	for _, tc := range []struct {
		name    string
		body    string
		removed []string
	}{
		// The final review's case (go/doc/testdata/b.go): a note of the
		// text on a const kept the import of package a
		{"note of the text", "const (\n\tC1 notExported = iota\n\tC4 notExported // repeats a hidden spec\n)\n", both},
		{"block note before a line comment", "const (\n\tC4 /* a strings note */ // a strings note\n)\n", both},
		// An import used only in a comment at the end of a line
		// (--comments=1) goes
		{"trailing comment", "var X = 1 // strings are joined\n", both},
		{"block comment in a line", "var X = /* strings */ 1\n", both},
		{"block comment over lines", "/* a\n   strings */\nvar X = 1\n", both},
		{"use after a block comment", "var X = /* note */ strings.ToUpper(\"x\")\n", onlyA},
		// A comment marker inside a literal hides no use after it
		{"string with //", "var U = \"http://x\" + strings.ToUpper(\"y\")\n", onlyA},
		{"raw string with //", "var R = `x // y` + strings.ToUpper(\"y\")\n", onlyA},
		{"rune quote", "var Q, W = '\"', strings.ToUpper(\"y\") // \"\n", onlyA},
		{"escaped quote", "var E = \"q\\\" // \" + strings.ToUpper(\"y\")\n", onlyA},
		// A word in a literal still counts, as before
		{"word in a string", "var S = \"strings\"\n", onlyA},
		// A raw string over lines is not read: its lines count as written
		{"raw string over lines", "var R = `line\n// strings\n`\n", onlyA},
		{"unclosed raw string", "var R = `line\n// strings\n", onlyA},
		{"unclosed block comment", "var X = 1 /* a\n strings\n", nil},
	} {
		code := "<file path=\"b.go\">\npackage b\n\nimport \"a\"\n\nimport \"strings\"\n\n" + tc.body + "</file>"
		assert.ElementsMatch(t, tc.removed, removedOf(code), tc.name)
	}
}

// A file with JSX, or a .jsx or .tsx file, keeps the import that binds React,
// which the classic JSX transform uses although the distilled text does not
// name it; other unused imports still go.
func TestJavaScriptFilterKeepsReactForJSX(t *testing.T) {
	code := "<file path=\"x\">\nimport React from 'react'\nimport * as React from 'react'\nimport { gone } from './gone'\nexport function App()\n</file>"
	for _, tc := range []struct {
		src       Source
		keepReact bool
	}{
		{Source{Path: "a.jsx"}, true},
		{Source{Path: "src/A.TSX"}, true},
		{Source{Path: "a.js", HasJSX: true}, true},
		{Source{Path: "stdin", HasJSX: true}, true},
		{Source{Path: "a.js"}, false},
		{Source{Path: "a.ts"}, false},
	} {
		filtered, _, err := FilterImportsOf(code, "javascript", 0, tc.src)
		require.NoError(t, err)
		assert.Equal(t, tc.keepReact, strings.Contains(filtered, "import React from 'react'"), "%+v", tc.src)
		assert.Equal(t, tc.keepReact, strings.Contains(filtered, "import * as React from 'react'"), "%+v", tc.src)
		assert.NotContains(t, filtered, "gone", "%+v", tc.src)
	}
}

// With the lines the formatter printed as imports (Source.ImportLines), only
// those are imports: a line of a template literal that looks like one stays,
// and a name in it counts as used. Without them every import-looking line is
// one.
func TestJavaScriptFilterOnlyMarkedImportLines(t *testing.T) {
	code := "<file path=\"x.ts\">\nimport { gone } from './gone'\nimport { kept } from './kept'\n" +
		"export const s = `\nimport React from 'react'\nkept(z)\n`\n</file>"
	filtered, removed, err := FilterImportsOf(code, "typescript", 0, Source{Path: "x.ts", ImportLines: map[int]bool{2: true, 3: true}})
	require.NoError(t, err)
	assert.Equal(t, "<file path=\"x.ts\">\nimport { kept } from './kept'\n"+
		"export const s = `\nimport React from 'react'\nkept(z)\n`\n</file>", filtered)
	assert.Equal(t, []string{"import { gone } from './gone'"}, removed)
	// Unmarked: the template's line is taken for an unused import.
	filtered, _, err = FilterImportsOf(code, "typescript", 0, Source{Path: "x.ts"})
	require.NoError(t, err)
	assert.NotContains(t, filtered, "import React from 'react'")
}

// When every import above a class goes, the blank line that set the class
// off from them goes too: the file does not open with a blank line. One that
// stays keeps it.
func TestJavaScriptFilterTrimsBlankLineAfterHeader(t *testing.T) {
	code := "<file path=\"a.ts\">\nimport { X } from 'x'\n\nexport class A {\n}\n</file>"
	filtered, _, err := FilterImportsOf(code, "typescript", 0, Source{Path: "a.ts", ImportLines: map[int]bool{2: true}})
	require.NoError(t, err)
	assert.Equal(t, "<file path=\"a.ts\">\nexport class A {\n}\n</file>", filtered)
	used := "<file path=\"a.ts\">\nimport { X } from 'x'\n\nexport class A extends X {\n}\n</file>"
	filtered, _, err = FilterImportsOf(used, "typescript", 0, Source{Path: "a.ts", ImportLines: map[int]bool{2: true}})
	require.NoError(t, err)
	assert.Equal(t, used, filtered)
}

func TestSearchForUsage(t *testing.T) {
	base := NewBaseFilter("test")

	tests := []struct {
		name          string
		code          string
		searchName    string
		importEndLine int
		expectedFound bool
	}{
		{
			name:          "simple usage",
			code:          "import foo\n\nbar = foo.method()",
			searchName:    "foo",
			importEndLine: 1,
			expectedFound: true,
		},
		{
			name:          "no usage",
			code:          "import foo\n\nbar = baz.method()",
			searchName:    "foo",
			importEndLine: 1,
			expectedFound: false,
		},
		{
			name:          "usage before import line",
			code:          "x = foo\nimport foo\n",
			searchName:    "foo",
			importEndLine: 2,
			expectedFound: false, // Should not find usage before imports
		},
		{
			name:          "word boundary test",
			code:          "import foo\n\nfoobar = 1",
			searchName:    "foo",
			importEndLine: 1,
			expectedFound: false, // Should not match partial words
		},
		{
			name:          "usage in string",
			code:          "import foo\n\nprint('using foo here')",
			searchName:    "foo",
			importEndLine: 1,
			expectedFound: true, // We do match in strings
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			found := base.SearchForUsage(tt.code, tt.searchName, tt.importEndLine)
			if found != tt.expectedFound {
				t.Errorf("SearchForUsage(%q) = %v, want %v", tt.searchName, found, tt.expectedFound)
			}
		})
	}
}
