// Package output renders core values without leaking provider implementation details.
package output

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/dipjyotimetia/devstrap/internal/core"
)

// ProviderStatus is a concise provider health state suitable for status output.
type ProviderStatus struct {
	Provider string `json:"provider"`
	Status   string `json:"status"`
}

// StatusReport is the versioned machine-readable payload for devstrap status.
type StatusReport struct {
	SchemaVersion    int              `json:"schema_version"`
	Providers        []ProviderStatus `json:"providers"`
	ManagedResources int              `json:"managed_resources"`
	DriftedResources int              `json:"drifted_resources"`
	Errors           int              `json:"errors"`
}

func RenderPlan(writer io.Writer, plan core.Plan, jsonOutput, color bool) error {
	plan.Sort()
	rendered := plan.Redacted()
	if jsonOutput {
		encoder := json.NewEncoder(writer)
		encoder.SetIndent("", "  ")
		return encoder.Encode(rendered)
	}
	if len(plan.Changes) == 0 && len(plan.Diagnostics) == 0 {
		_, err := fmt.Fprintln(writer, "No changes required.")
		return err
	}
	for _, change := range rendered.Changes {
		if _, err := fmt.Fprintf(writer, "%s %s", strings.ToUpper(string(change.Action)), change.Resource.String()); err != nil {
			return err
		}
		if change.Message != "" {
			if _, err := fmt.Fprintf(writer, " — %s", change.Message); err != nil {
				return err
			}
		}
		if _, err := fmt.Fprintln(writer); err != nil {
			return err
		}
	}
	for _, diagnostic := range plan.Diagnostics {
		severity := diagnostic.Severity
		if severity == "" {
			severity = string(diagnostic.Status)
		}
		message := diagnostic.Message
		if message == "" {
			message = diagnostic.Title
		}
		if _, err := fmt.Fprintf(writer, "%s: %s\n", strings.ToUpper(severity), message); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintf(writer, "Summary: %d create, %d update, %d unchanged, %d unavailable\n", plan.Summary.Create, plan.Summary.Update, plan.Summary.Noop, plan.Summary.Unavailable)
	return err
}

// RenderDiff displays the complete desired-versus-observed values, including
// resources that are already reconciled. JSON preserves the stable Plan schema.
func RenderDiff(writer io.Writer, plan core.Plan, jsonOutput bool) error {
	plan.Sort()
	rendered := plan.Redacted()
	if jsonOutput {
		encoder := json.NewEncoder(writer)
		encoder.SetIndent("", "  ")
		return encoder.Encode(rendered)
	}
	if len(plan.Changes) == 0 {
		_, err := fmt.Fprintln(writer, "No managed resources.")
		return err
	}
	table := tabwriter.NewWriter(writer, 0, 0, 2, ' ', 0)
	if _, err := fmt.Fprintln(table, "RESOURCE\tDESIRED\tACTUAL"); err != nil {
		return err
	}
	for _, change := range rendered.Changes {
		if _, err := fmt.Fprintf(table, "%s\t%s\t%s\n", change.Resource.String(), printableValue(change.After), printableValue(change.Before)); err != nil {
			return err
		}
	}
	return table.Flush()
}

// RenderStatus summarizes provider availability and declared-state drift.
func RenderStatus(writer io.Writer, plan core.Plan, providerNames []string, jsonOutput bool) error {
	report := statusReport(plan, providerNames)
	if jsonOutput {
		encoder := json.NewEncoder(writer)
		encoder.SetIndent("", "  ")
		return encoder.Encode(report)
	}
	table := tabwriter.NewWriter(writer, 0, 0, 2, ' ', 0)
	if _, err := fmt.Fprintln(table, "Provider\tStatus"); err != nil {
		return err
	}
	for _, provider := range report.Providers {
		if _, err := fmt.Fprintf(table, "%s\t%s\n", provider.Provider, provider.Status); err != nil {
			return err
		}
	}
	if err := table.Flush(); err != nil {
		return err
	}
	_, err := fmt.Fprintf(writer, "\nManaged resources: %d\nDrifted resources: %d\nErrors: %d\n", report.ManagedResources, report.DriftedResources, report.Errors)
	return err
}

func statusReport(plan core.Plan, providerNames []string) StatusReport {
	states := make(map[string]string, len(providerNames))
	for _, provider := range providerNames {
		if provider != "" {
			states[provider] = "healthy"
		}
	}
	report := StatusReport{SchemaVersion: core.JSONSchemaVersion}
	for _, change := range plan.Changes {
		report.ManagedResources++
		if _, known := states[change.Resource.Provider]; !known {
			states[change.Resource.Provider] = "healthy"
		}
		if change.Action == core.ActionCreate || change.Action == core.ActionUpdate {
			report.DriftedResources++
			if states[change.Resource.Provider] == "healthy" {
				states[change.Resource.Provider] = "drift"
			}
		}
	}
	for _, diagnostic := range plan.Diagnostics {
		if diagnostic.Provider == "" {
			continue
		}
		if _, known := states[diagnostic.Provider]; !known {
			states[diagnostic.Provider] = "healthy"
		}
		switch diagnosticLevel(diagnostic) {
		case "error", "fail":
			report.Errors++
			states[diagnostic.Provider] = "error"
		case "warning":
			if states[diagnostic.Provider] != "error" {
				states[diagnostic.Provider] = "warning"
			}
		}
	}
	names := make([]string, 0, len(states))
	for name := range states {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		report.Providers = append(report.Providers, ProviderStatus{Provider: name, Status: states[name]})
	}
	return report
}

func diagnosticLevel(diagnostic core.Diagnostic) string {
	if diagnostic.Severity != "" {
		return strings.ToLower(diagnostic.Severity)
	}
	return strings.ToLower(string(diagnostic.Status))
}

func printableValue(value string) string {
	if value == "" {
		return "missing"
	}
	return value
}
