package expr

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"cel.dev/cel-go/cel"

	"github.com/tung-dnt/goraph/internal/ir"
)

// TestDifferential evaluates every supported construct with cel-go and with the generated Go,
// and requires the same result on every input (ADR 0004).
func TestDifferential(t *testing.T) {
	exprs := []string{
		`input.n == 3`, `input.n != 3`, `input.n < 3`, `input.n <= 3`, `input.n > 3`, `input.n >= 3`,
		`input.n >= -2`, `input.s == "b"`, `input.s < "b"`, `input.s >= ""`,
		`input.ok`, `!input.ok`, `input.ok == true`, `input.ok != input.inner.ok`,
		`input.ok && input.n > 0`, `input.ok || input.n > 0`, `!(input.ok || input.n > 0)`,
		`!input.ok && input.inner.n == input.n`, `input.n != 0 == input.ok`,
		`(input.ok || input.inner.ok) && !(input.s == "a")`, `input.inner.s <= input.s`,
	}
	type rec struct {
		N  int
		Ok bool
		S  string
	}
	type in struct {
		rec
		Inner rec
	}
	inputs := []in{
		{rec{3, true, "a"}, rec{3, false, "b"}},
		{rec{-5, false, ""}, rec{0, true, "zz"}},
		{rec{0, true, "b"}, rec{0, true, "b"}},
		{rec{9223372036854775807, false, "ä"}, rec{-9223372036854775808, false, "a"}},
	}
	fields := []ir.Field{{Name: "n", Type: "int"}, {Name: "ok", Type: "bool"}, {Name: "s", Type: "string"}}
	p := &ir.Program{Records: []ir.Record{
		{ID: "t.in", Fields: append(append([]ir.Field{}, fields...), ir.Field{Name: "inner", Type: "t.rec"})},
		{ID: "t.rec", Fields: fields},
	}}
	scope := Scope{Program: p, Vars: map[string]Var{"input": {Go: "in", Type: "t.in"}}}

	env, err := cel.NewEnv(cel.ClearMacros(), cel.Variable("input", cel.DynType))
	if err != nil {
		t.Fatal(err)
	}
	var goExprs []string
	want := make([][]string, len(inputs))
	for _, src := range exprs {
		g, _, err := Compile(src, scope)
		if err != nil {
			t.Fatalf("Compile(%q): %v", src, err)
		}
		goExprs = append(goExprs, g)
		parsed, iss := env.Parse(src)
		if iss.Err() != nil {
			t.Fatal(iss.Err())
		}
		prg, err := env.Program(parsed)
		if err != nil {
			t.Fatal(err)
		}
		for i, x := range inputs {
			m := func(r rec) map[string]any { return map[string]any{"n": int64(r.N), "ok": r.Ok, "s": r.S} }
			act := m(x.rec)
			act["inner"] = m(x.Inner)
			v, _, err := prg.Eval(map[string]any{"input": act})
			if err != nil {
				t.Fatalf("cel %q: %v", src, err)
			}
			want[i] = append(want[i], fmt.Sprint(v.Value()))
		}
	}

	var prog strings.Builder
	prog.WriteString("package main\n\nimport \"fmt\"\n\ntype Rec struct {\n\tN  int\n\tOk bool\n\tS  string\n}\n\ntype In struct {\n\tN     int\n\tOk    bool\n\tS     string\n\tInner Rec\n}\n\nfunc main() {\n\tfor _, in := range []In{\n")
	for _, x := range inputs {
		fmt.Fprintf(&prog, "\t\t{%d, %t, %q, Rec{%d, %t, %q}},\n", x.N, x.Ok, x.S, x.Inner.N, x.Inner.Ok, x.Inner.S)
	}
	prog.WriteString("\t} {\n\t\tfmt.Println(" + strings.Join(goExprs, ", ") + ")\n\t}\n}\n")
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module diff\n\ngo 1.27\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(prog.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "run", ".")
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go run: %v\n%s\n%s", err, out, prog.String())
	}
	got := strings.Split(strings.TrimSpace(string(out)), "\n")
	for i := range inputs {
		g := strings.Fields(got[i])
		for j, src := range exprs {
			if g[j] != want[i][j] {
				t.Errorf("input %d: %s: Go %s, CEL %s", i, src, g[j], want[i][j])
			}
		}
	}
}
