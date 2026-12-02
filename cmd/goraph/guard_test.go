package main

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/tung-dnt/goraph/internal/diag"
	"github.com/tung-dnt/goraph/internal/schematest"
)

// The fail fixture is clean for golangci-lint and holds one race, two leaks and one failing test: it passes the
// commit tier and fails the ci tier.
const guardFixture = "../../testdata/guard/gotest/fail"

func TestGuardCheckTier(t *testing.T) {
	if code, out := goraph(t, "-C", guardFixture, "guard", "check", "--tier", "nightly"); code != diag.ExitConfig || !strings.Contains(out, `tier "nightly": want commit or ci`) {
		t.Errorf("an unknown tier: exit %d, want 2\n%s", code, out)
	}
	if code, out := goraph(t, "-C", guardFixture, "guard", "check"); code != diag.ExitPass || !strings.Contains(out, "0 diagnostics") {
		t.Errorf("the default tier is commit and does not run go test: exit %d\n%s", code, out)
	}

	var stdout bytes.Buffer
	if code := run([]string{"-C", guardFixture, "guard", "check", "--tier", "ci", "--format", "json"}, &stdout, &stdout); code != diag.ExitViolation {
		t.Errorf("--tier ci: exit %d, want 1\n%s", code, stdout.String())
	}
	var doc any
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("%v\n%s", err, stdout.String())
	}
	if err := schematest.Validate(t, "diagnostic.schema.json", doc); err != nil {
		t.Errorf("the report does not follow the schema: %v\n%s", err, stdout.String())
	}
	var rep diag.Report
	if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(rep.Diagnostics, func(d diag.Diagnostic) bool { return d.RuleID == "CON-001" && d.Status == diag.Fail }) {
		t.Errorf("--tier ci reports no CON-001 FAIL for the race fixture: %+v", rep.Diagnostics)
	}
}
