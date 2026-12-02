package arch

import (
	"fmt"
	"go/types"
	"regexp"
	"slices"
	"strings"
)

// Capability is something the code of a package can do to the world. It is one of the names of the capability enum of
// schemas/architecture.schema.json, parsed once at load by ParseCapability: nothing after that holds a free string.
type Capability string

// ConcurrencySpawn is what a go statement does.
const ConcurrencySpawn Capability = "concurrency.spawn"

// capabilities is the enum of the schema, in its order; a test keeps the two in step.
var capabilities = []Capability{
	"database.read", "database.write", "database.raw_sql", "database.schema_modify", "transaction.manage",
	"network.inbound", "network.outbound", "network.raw_socket",
	"event.publish", "event.consume",
	ConcurrencySpawn, "concurrency.parallel", "concurrency.lock", "concurrency.channel", "concurrency.background",
	"filesystem.read", "filesystem.write", "process.execute", "environment.read",
	"state.transition", "cache.read", "cache.write", "secret.read", "telemetry.emit", "sensitive_data.log",
}

// ParseCapability reads one capability name.
func ParseCapability(s string) (Capability, error) {
	c := Capability(s)
	if !slices.Contains(capabilities, c) {
		return "", fmt.Errorf("%q is not a capability: they are %s", s, joinCapabilities(capabilities))
	}
	return c, nil
}

func joinCapabilities(cs []Capability) string {
	names := make([]string, len(cs))
	for i, c := range cs {
		names[i] = string(c)
	}
	return strings.Join(names, ", ")
}

// Binding says that a call of a symbol, or a reference to it (a method value or expression is a call waiting to
// happen), has capabilities. It matches by the identity of the function the compiler resolved, never by the name an
// import was given.
type Binding struct {
	Package string       // import path
	Symbol  string       // "Func", "Type.Method", "Type.*", or a trailing-* glob such as "Queries.Create*"; "" is every exported symbol
	Caps    []Capability // what a call of the symbol does
	sym     symbol
}

// symbol is a parsed Binding.Symbol.
type symbol struct {
	typ    string // the type a method is declared on, "" for a package-level function
	name   string // the name, or its prefix when prefix is set
	prefix bool   // the symbol ends in *
	all    bool   // every exported symbol of the package
}

const identPattern = `[A-Za-z_][A-Za-z0-9_]*`

var symbolSyntax = regexp.MustCompile(`^(?:(` + identPattern + `)\.)?(` + identPattern + `)?(\*)?$`)

func parseSymbol(s string) (symbol, error) {
	if s == "" {
		return symbol{all: true}, nil
	}
	m := symbolSyntax.FindStringSubmatch(s)
	if m == nil || m[2] == "" && (m[1] == "" || m[3] == "") {
		return symbol{}, fmt.Errorf("%q is not Func, Type.Method, Type.*, or a name with a trailing * such as Queries.Create*", s)
	}
	return symbol{typ: m[1], name: m[2], prefix: m[3] != ""}, nil
}

// recvName is the name of the type a method is declared on, "" when the receiver has none (an interface literal).
// isMethod says whether f has a receiver at all. f is a generic function's or method's origin, not an instance.
func recvName(f *types.Func) (name string, isMethod bool) {
	sig, ok := f.Type().(*types.Signature)
	if !ok || sig.Recv() == nil {
		return "", false
	}
	t := types.Unalias(sig.Recv().Type())
	if p, ok := t.(*types.Pointer); ok {
		t = types.Unalias(p.Elem())
	}
	if n, ok := t.(*types.Named); ok {
		return n.Obj().Name(), true
	}
	return "", true
}

func (s symbol) matches(f *types.Func) bool {
	if s.all {
		return f.Exported()
	}
	recv, isMethod := recvName(f)
	if isMethod != (s.typ != "") || recv != s.typ {
		return false
	}
	if s.prefix {
		return strings.HasPrefix(f.Name(), s.name)
	}
	return f.Name() == s.name
}

// matches reports whether f, the origin of the function a call resolved to, is what b binds.
func (b Binding) matches(f *types.Func) bool {
	return f.Pkg() != nil && f.Pkg().Path() == b.Package && b.sym.matches(f)
}
