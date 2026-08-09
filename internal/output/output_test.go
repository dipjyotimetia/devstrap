package output

import (
	"bytes"
	"strings"
	"testing"

	"github.com/dipjyotimetia/devstrap/internal/core"
)

func TestRenderPlanTextAndJSONAreStable(t *testing.T) {
	plan := core.Plan{SchemaVersion: core.JSONSchemaVersion, Changes: []core.Change{{Resource: core.ResourceID{Provider: "brew", Type: "formula", Name: "git"}, Action: core.ActionCreate}}}
	var text bytes.Buffer
	if err := RenderPlan(&text, plan, false, false); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text.String(), "CREATE brew.formula.git") {
		t.Fatalf("%q", text.String())
	}
	var json bytes.Buffer
	if err := RenderPlan(&json, plan, true, false); err != nil {
		t.Fatal(err)
	}
	if got := json.String(); !strings.Contains(got, `"schema_version": 1`) {
		t.Fatalf("%q", got)
	}
}

func TestRenderPlanStatesWhenNoChangesAreRequired(t *testing.T) {
	var output bytes.Buffer
	if err := RenderPlan(&output, core.Plan{SchemaVersion: core.JSONSchemaVersion}, false, false); err != nil {
		t.Fatal(err)
	}
	if got := output.String(); got != "No changes required.\n" {
		t.Fatalf("output = %q", got)
	}
}

func TestRenderPlanRendersTypedDiagnostic(t *testing.T) {
	var output bytes.Buffer
	plan := core.Plan{SchemaVersion: core.JSONSchemaVersion, Diagnostics: []core.Diagnostic{{Status: core.DiagnosticWarning, Title: "GitHub CLI is not authenticated"}}}
	if err := RenderPlan(&output, plan, false, false); err != nil {
		t.Fatal(err)
	}
	if got := output.String(); !strings.Contains(got, "WARNING: GitHub CLI is not authenticated") {
		t.Fatalf("output = %q", got)
	}
}
