package conformance

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Naming a type with --expand keeps the bodies of the methods declared for
// it outside the type, as for the methods nested in a class: in Go every
// method whose receiver's base type matches (also in a file without the
// type), in Rust every member of an impl block whose self type matches (impl
// Type and impl Trait for Type). A plain function returning the type is no
// method of it, and the pattern counts as matched (no note).
func TestExpandTypeKeepsMethodsDeclaredOutsideIt(t *testing.T) {
	dir := t.TempDir()
	writeProject(t, dir, map[string]string{
		"kind.go": "package k\n\ntype Kind int\n\nfunc (k Kind) String() string {\n\treturn \"kind\"\n}\n\n" +
			"type Server struct{ port int }\n\nfunc (s *Server) Run() error {\n\treturn nil\n}\n\n" +
			"func NewServer() *Server {\n\treturn &Server{port: 80}\n}\n\n" +
			"type Set[T comparable] struct{ m map[T]bool }\n\nfunc (s *Set[T]) Add(v T) {\n\ts.m[v] = true\n}\n\n" +
			"type Lister interface {\n\tList() []string\n}\n",
		"stop.go": "package k\n\nfunc (s *Server) Stop() error {\n\treturn errStopped\n}\n",
		"repo.rs": "use std::fmt;\n\npub enum Color {\n    Red,\n    Green,\n}\n\n" +
			"impl Color {\n    pub fn code(&self) -> u8 {\n        match self {\n            Color::Red => 1,\n            Color::Green => 2,\n        }\n    }\n}\n\n" +
			"impl fmt::Display for Color {\n    fn fmt(&self, f: &mut fmt::Formatter) -> fmt::Result {\n        write!(f, \"color\")\n    }\n}\n\n" +
			"pub struct Service;\n\nimpl Service {\n    pub fn run(&self) -> i32 {\n        service_run()\n    }\n}\n",
	})
	bodies := []string{`return "kind"`, "return nil", "&Server{port: 80}", "s.m[v] = true", "return errStopped", "Color::Red => 1", `write!(f, "color")`, "service_run()"}
	for _, tc := range []struct {
		args []string
		kept []string // the bodies the output shows; every other one is left out
	}{
		{[]string{"kind.go"}, nil},
		{[]string{"kind.go", "--expand=Kind,Server,Set"}, []string{`return "kind"`, "return nil", "s.m[v] = true"}},
		{[]string{"kind.go", "--expand=Kind"}, []string{`return "kind"`}},
		{[]string{"stop.go", "--expand=Server"}, []string{"return errStopped"}},
		{[]string{"repo.rs"}, nil},
		{[]string{"repo.rs", "--expand=Color"}, []string{"Color::Red => 1", `write!(f, "color")`}},
		{[]string{"repo.rs", "--expand=Service"}, []string{"service_run()"}},
	} {
		what := strings.Join(tc.args, " ")
		out, stderr, code := aidRun(t, dir, nil, append(tc.args, "--stdout", "--summary-type=off")...)
		require.Equal(t, 0, code, "%s: %s", what, stderr)
		assert.Empty(t, stderr, what)
		for _, body := range bodies {
			assert.Equal(t, slices.Contains(tc.kept, body), strings.Contains(out, body), "%s: body %q shown", what, body)
		}
	}
}
