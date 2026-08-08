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
