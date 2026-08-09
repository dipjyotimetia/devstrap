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
	if err := RenderPlan(&text, plan, RenderOptions{Color: false}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text.String(), "CREATE brew.formula.git") {
		t.Fatalf("%q", text.String())
	}
	var json bytes.Buffer
	if err := RenderPlan(&json, plan, RenderOptions{JSON: true}); err != nil {
		t.Fatal(err)
	}
	if got := json.String(); !strings.Contains(got, `"schema_version": 1`) {
		t.Fatalf("%q", got)
	}
}

func TestRenderPlanStatesWhenNoChangesAreRequired(t *testing.T) {
	var output bytes.Buffer
	if err := RenderPlan(&output, core.Plan{SchemaVersion: core.JSONSchemaVersion}, RenderOptions{}); err != nil {
		t.Fatal(err)
	}
	if got := output.String(); got != "No changes required.\n" {
		t.Fatalf("output = %q", got)
	}
}

func TestRenderPlanRendersTypedDiagnostic(t *testing.T) {
	var output bytes.Buffer
	plan := core.Plan{SchemaVersion: core.JSONSchemaVersion, Diagnostics: []core.Diagnostic{{Status: core.DiagnosticWarning, Title: "GitHub CLI is not authenticated"}}}
	if err := RenderPlan(&output, plan, RenderOptions{}); err != nil {
		t.Fatal(err)
	}
	if got := output.String(); !strings.Contains(got, "WARNING: GitHub CLI is not authenticated") {
		t.Fatalf("output = %q", got)
	}
}

func TestRenderDiffShowsDesiredAndActualValues(t *testing.T) {
	plan := core.Plan{SchemaVersion: core.JSONSchemaVersion, Changes: []core.Change{
		{Resource: core.ResourceID{Provider: "mise", Type: "tool", Name: "go"}, Action: core.ActionNoop, Before: "1.26", After: "1.26"},
		{Resource: core.ResourceID{Provider: "git", Type: "setting", Name: "init.defaultBranch"}, Action: core.ActionUpdate, Before: "master", After: "main"},
	}}
	var rendered bytes.Buffer
	if err := RenderDiff(&rendered, plan, RenderOptions{}); err != nil {
		t.Fatal(err)
	}
	text := rendered.String()
	for _, expected := range []string{"RESOURCE", "DESIRED", "ACTUAL", "git.setting.init.defaultBranch", "main", "master", "mise.tool.go", "1.26"} {
		if !strings.Contains(text, expected) {
			t.Fatalf("diff output missing %q: %q", expected, text)
		}
	}
}

func TestRenderStatusSummarizesProviderHealthAndDrift(t *testing.T) {
	plan := core.Plan{SchemaVersion: core.JSONSchemaVersion,
		Changes: []core.Change{
			{Resource: core.ResourceID{Provider: "git", Type: "setting", Name: "core.autocrlf"}, Action: core.ActionNoop},
			{Resource: core.ResourceID{Provider: "mise", Type: "tool", Name: "go"}, Action: core.ActionUpdate},
		},
		Diagnostics: []core.Diagnostic{{Provider: "github", Status: core.DiagnosticWarning, Title: "GitHub CLI is not authenticated"}},
	}
	var rendered bytes.Buffer
	if err := RenderStatus(&rendered, plan, []string{"git", "github", "mise"}, RenderOptions{}); err != nil {
		t.Fatal(err)
	}
	text := rendered.String()
	for _, expected := range []string{"Provider", "git", "healthy", "github", "warning", "mise", "drift", "Managed resources: 2", "Drifted resources: 1", "Errors: 0"} {
		if !strings.Contains(text, expected) {
			t.Fatalf("status output missing %q: %q", expected, text)
		}
	}
}

func TestRenderedPlansRedactSensitiveChangeValues(t *testing.T) {
	secret := "person@example.test"
	plan := core.Plan{SchemaVersion: core.JSONSchemaVersion, Changes: []core.Change{{
		Resource:  core.ResourceID{Provider: "git", Type: "setting", Name: "user.email"},
		Action:    core.ActionUpdate,
		Before:    "old@example.test",
		After:     secret,
		Sensitive: true,
	}}}
	for _, render := range []func(*bytes.Buffer) error{
		func(buffer *bytes.Buffer) error { return RenderPlan(buffer, plan, RenderOptions{JSON: true}) },
		func(buffer *bytes.Buffer) error { return RenderPlan(buffer, plan, RenderOptions{}) },
		func(buffer *bytes.Buffer) error { return RenderDiff(buffer, plan, RenderOptions{JSON: true}) },
		func(buffer *bytes.Buffer) error { return RenderDiff(buffer, plan, RenderOptions{}) },
	} {
		var buffer bytes.Buffer
		if err := render(&buffer); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(buffer.String(), secret) || strings.Contains(buffer.String(), "old@example.test") {
			t.Fatalf("sensitive value leaked: %q", buffer.String())
		}
	}
}

func TestHumanRenderersKeepStylesOutOfNoColorOutput(t *testing.T) {
	plan := core.Plan{SchemaVersion: core.JSONSchemaVersion, Changes: []core.Change{{
		Resource: core.ResourceID{Provider: "brew", Type: "formula", Name: "git"},
		Action:   core.ActionCreate,
	}}}
	for _, render := range []func(*bytes.Buffer) error{
		func(buffer *bytes.Buffer) error { return RenderPlan(buffer, plan, RenderOptions{}) },
		func(buffer *bytes.Buffer) error { return RenderDiff(buffer, plan, RenderOptions{}) },
		func(buffer *bytes.Buffer) error { return RenderStatus(buffer, plan, []string{"brew"}, RenderOptions{}) },
	} {
		var buffer bytes.Buffer
		if err := render(&buffer); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(buffer.String(), "\x1b[") {
			t.Fatalf("--no-color output contains ANSI: %q", buffer.String())
		}
	}
}
