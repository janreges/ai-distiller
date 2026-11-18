package conf

// CONF_FILE_NOTE

import (
	"io" // CONF_IMPORT_TRAILING
	// CONF_IMPORT_DOC
	"strings" // CONF_DROPPED_IMPORT_NOTE
	// CONF_IMPORT_END
)

// CONF_LINE_COMMENT

// CONF_DOC_COMMENT
type ConfWidget struct {
	ConfField int
}

func (w *ConfWidget) ConfPublic() string {
	a := "CONF_BODY_A"
	return a
}

// CONF_PRIVATE_DOC
func (w *ConfWidget) confPrivate() string {
	// CONF_HIDDEN_BODY_NOTE
	return strings.Repeat("-", w.ConfField)
}

func (w *ConfWidget) ConfOther() string {
	b := "CONF_BODY_B"
	return b
}

func (w *ConfWidget) ConfBranch(n int) string {
	// CONF_BODY_NOTE
	if n > w.ConfField {
		return "CONF_BODY_D"
	}
	return ""
}

// ConfReadCloser embeds two interfaces and declares a method.
type ConfReadCloser interface {
	io.Reader
	io.Closer
	// CONF_METHOD_DOC
	ConfExtra() int // CONF_METHOD_TRAILING
}

// ConfLate embeds an interface after its method.
type ConfLate interface {
	ConfFirst()
	// CONF_EMBED_DOC
	io.Writer // CONF_EMBED_TRAILING
}

// ConfNumber is a type-set constraint.
type ConfNumber interface {
	~int | ~int64
}

// ConfID is a defined type, a new type.
type ConfID int

// ConfName is an alias, another name for string.
type ConfName = string

// ConfHandler is a defined function type.
type ConfHandler func(w io.Writer, n int) error

// ConfRouter holds a middleware stack.
type ConfRouter struct {
	ConfStack []func(io.Writer) io.Writer
}

// ConfMap takes function-typed parameters.
func ConfMap(items []int, f func(int) (string, error), opts ...func(*ConfWidget)) []string {
	return nil
}

// ConfRecord has commented fields.
type ConfRecord struct {
	// CONF_FIELD_DOC
	ConfNote   string // CONF_FIELD_TRAILING
	confSecret int    // CONF_HIDDEN_FIELD_NOTE
}

// ConfTagged has tagged fields.
type ConfTagged struct {
	ConfJSON   string `json:"conf_json,omitempty"`
	ConfWidget `conf:"embedded"`
}

// ConfPair is an alias of a struct literal.
type ConfPair = struct {
	ConfLeft int
}

const (
	ConfLimit     = 10 // CONF_CONST_TRAILING
	confHiddenMax = 20 // CONF_HIDDEN_CONST_NOTE
)

const (
	ConfFirst = iota // CONF_IOTA_NOTE
	ConfSecond
)

// ConfLevel is a level.
type ConfLevel int

// CONF_GROUP_DOC
const ( // CONF_GROUP_OPEN_NOTE
	_ ConfLevel = iota
	// CONF_SPEC_DOC
	ConfLow
	ConfHigh

	// CONF_GROUP_END
)

const (
	ConfKindA ConfLevel = iota
	confKindB           = 7
	ConfKindC
	confKindD ConfLevel = iota * 10
	ConfKindE
)

const (
	ConfStepA = iota
	confStepB
	ConfStepC // CONF_STEP_NOTE
	ConfStepD
)

const (
	_                = iota
	ConfKB ConfLevel = 1 << (10 * iota)
	ConfMB
)

var ConfHead, confTail = confSplit()

const ConfX, ConfY = 1, 2

// CONF_SPEC_HIDDEN_FIRST_DOC
const confLo, ConfHi = 1, 9

var ConfWide, confTall int // CONF_SPEC_HIDDEN_LAST_NOTE

var ConfKey, confSecret = "conf-public", "CONF_SECRET_VALUE"

type ConfKind int // CONF_TYPE_TRAILING

// ConfZero has a receiver without a name.
func (ConfKind) ConfZero() ConfKind { return 0 }

func ConfQuick() int { return 1 } // CONF_FUNC_TRAILING

func confHiddenQuick() int { return 2 } // CONF_HIDDEN_FUNC_NOTE

// ConfOpen has a commented parameter.
func ConfOpen(
	path string, // CONF_PARAM_NOTE
) error {
	return nil
}

// ConfTable is a commented table.
var ConfTable = map[string]int{
	"a": 1, // CONF_VALUE_NOTE
}

var confHiddenTable = []int{
	1, // CONF_HIDDEN_VALUE_NOTE
}

func confSplit() (int, int) { return 1, 2 }
