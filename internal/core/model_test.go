package core

import "testing"

func TestPlanSortsChangesByProviderTypeAndName(t *testing.T) {
	plan := Plan{SchemaVersion: 1, Changes: []Change{
		{Resource: ResourceID{Provider: "mise", Type: "tool", Name: "node"}},
		{Resource: ResourceID{Provider: "brew", Type: "formula", Name: "git"}},
		{Resource: ResourceID{Provider: "brew", Type: "cask", Name: "visual-studio-code"}},
	}}
	plan.Sort()
	if got := plan.Changes[0].Resource; got.Provider != "brew" || got.Type != "cask" {
		t.Fatalf("first = %#v", got)
	}
	if got := plan.Changes[1].Resource; got.Name != "git" {
		t.Fatalf("second = %#v", got)
	}
}

func TestDiagnosticSupportsTypedStatusFields(t *testing.T) {
	diagnostic := Diagnostic{ID: "github.auth", Provider: "github", Status: DiagnosticWarning, Title: "GitHub CLI is not authenticated", Remediation: "Run gh auth login yourself."}
	if diagnostic.Status != DiagnosticWarning || diagnostic.ID == "" || diagnostic.Title == "" {
		t.Fatalf("diagnostic = %#v", diagnostic)
	}
}

func TestPlanSummaryCountsDiagnosticErrors(t *testing.T) {
	plan := Plan{Diagnostics: []Diagnostic{
		{Severity: "error", Message: "legacy error"},
		{Status: DiagnosticFail, Title: "typed failure"},
		{Status: DiagnosticWarning, Title: "warning"},
	}}
	plan.Sort()
	if plan.Summary.Errors != 2 {
		t.Fatalf("error summary = %d, want 2", plan.Summary.Errors)
	}
}
