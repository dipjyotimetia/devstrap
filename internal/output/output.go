// Package output renders core values without leaking provider implementation details.
package output

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"text/tabwriter"

	"charm.land/lipgloss/v2"

	"github.com/dipjyotimetia/devstrap/internal/core"
)

// RenderOptions applies a single output policy to every renderer. JSON is
// intentionally unstyled; Color controls only human-readable output.
type RenderOptions struct {
	JSON  bool
	Color bool
}

type humanRenderer struct {
	writer io.Writer
	color  bool
}

var (
	actionStyle      = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("39"))
	warningStyle     = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("214"))
	errorStyle       = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("196"))
	headingStyle     = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("75"))
	summaryStyle     = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("111"))
	healthyStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("42"))
	driftStyle       = lipgloss.NewStyle().Foreground(lipgloss.Color("214"))
	statusErrorStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("196"))
)

func (r humanRenderer) line(value string) error {
	if r.color {
		_, err := lipgloss.Fprintln(r.writer, value)
		return err
	}
	_, err := fmt.Fprintln(r.writer, value)
	return err
}

func (r humanRenderer) text(value string) error {
	if r.color {
		_, err := lipgloss.Fprint(r.writer, value)
		return err
	}
	_, err := fmt.Fprint(r.writer, value)
	return err
}

func (r humanRenderer) styled(style lipgloss.Style, value string) string {
	if !r.color {
		return value
	}
	return style.Render(value)
}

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

func RenderPlan(writer io.Writer, plan core.Plan, options RenderOptions) error {
	plan.Sort()
	rendered := plan.Redacted()
	if options.JSON {
		encoder := json.NewEncoder(writer)
		encoder.SetIndent("", "  ")
		return encoder.Encode(rendered)
	}
	renderer := humanRenderer{writer: writer, color: options.Color}
	if len(plan.Changes) == 0 && len(plan.Diagnostics) == 0 {
		return renderer.line("No changes required.")
	}
	for _, change := range rendered.Changes {
		line := renderer.styled(actionStyle, strings.ToUpper(string(change.Action))) + " " + change.Resource.String()
		if change.Message != "" {
			line += " — " + change.Message
		}
		if err := renderer.line(line); err != nil {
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
		if err := renderer.line(renderer.styled(diagnosticStyle(severity), strings.ToUpper(severity)) + ": " + message); err != nil {
			return err
		}
	}
	return renderer.line(renderer.styled(summaryStyle, "Summary") + fmt.Sprintf(": %d create, %d update, %d unchanged, %d unavailable", plan.Summary.Create, plan.Summary.Update, plan.Summary.Noop, plan.Summary.Unavailable))
}

// RenderDiff displays the complete desired-versus-observed values, including
// resources that are already reconciled. JSON preserves the stable Plan schema.
func RenderDiff(writer io.Writer, plan core.Plan, options RenderOptions) error {
	plan.Sort()
	rendered := plan.Redacted()
	if options.JSON {
		encoder := json.NewEncoder(writer)
		encoder.SetIndent("", "  ")
		return encoder.Encode(rendered)
	}
	renderer := humanRenderer{writer: writer, color: options.Color}
	if len(plan.Changes) == 0 {
		return renderer.line("No managed resources.")
	}
	var tableOutput strings.Builder
	table := tabwriter.NewWriter(&tableOutput, 0, 0, 2, ' ', 0)
	if _, err := fmt.Fprintln(table, "RESOURCE\tDESIRED\tACTUAL"); err != nil {
		return err
	}
	for _, change := range rendered.Changes {
		if _, err := fmt.Fprintf(table, "%s\t%s\t%s\n", change.Resource.String(), printableValue(change.After), printableValue(change.Before)); err != nil {
			return err
		}
	}
	if err := table.Flush(); err != nil {
		return err
	}
	return renderer.text(styleDiffTable(tableOutput.String(), renderer))
}

// RenderStatus summarizes provider availability and declared-state drift.
func RenderStatus(writer io.Writer, plan core.Plan, providerNames []string, options RenderOptions) error {
	report := statusReport(plan, providerNames)
	if options.JSON {
		encoder := json.NewEncoder(writer)
		encoder.SetIndent("", "  ")
		return encoder.Encode(report)
	}
	renderer := humanRenderer{writer: writer, color: options.Color}
	var tableOutput strings.Builder
	table := tabwriter.NewWriter(&tableOutput, 0, 0, 2, ' ', 0)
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
	if err := renderer.text(styleStatusTable(tableOutput.String(), report.Providers, renderer)); err != nil {
		return err
	}
	return renderer.line("\n" + renderer.styled(summaryStyle, "Managed resources") + fmt.Sprintf(": %d\n", report.ManagedResources) + renderer.styled(summaryStyle, "Drifted resources") + fmt.Sprintf(": %d\n", report.DriftedResources) + renderer.styled(summaryStyle, "Errors") + fmt.Sprintf(": %d", report.Errors))
}

func styleDiffTable(table string, renderer humanRenderer) string {
	if !renderer.color {
		return table
	}
	table = strings.Replace(table, "RESOURCE", renderer.styled(headingStyle, "RESOURCE"), 1)
	table = strings.Replace(table, "DESIRED", renderer.styled(headingStyle, "DESIRED"), 1)
	return strings.Replace(table, "ACTUAL", renderer.styled(headingStyle, "ACTUAL"), 1)
}

func styleStatusTable(table string, providers []ProviderStatus, renderer humanRenderer) string {
	if !renderer.color {
		return table
	}
	table = strings.Replace(table, "Provider", renderer.styled(headingStyle, "Provider"), 1)
	table = strings.Replace(table, "Status", renderer.styled(headingStyle, "Status"), 1)
	for _, provider := range providers {
		table = strings.Replace(table, provider.Status, renderer.styled(statusStyle(provider.Status), provider.Status), 1)
	}
	return table
}

func diagnosticStyle(severity string) lipgloss.Style {
	switch strings.ToLower(severity) {
	case "error", "fail":
		return errorStyle
	case "warning", "warn":
		return warningStyle
	default:
		return headingStyle
	}
}

func statusStyle(status string) lipgloss.Style {
	switch strings.ToLower(status) {
	case "healthy":
		return healthyStyle
	case "drift", "warning":
		return driftStyle
	case "error":
		return statusErrorStyle
	default:
		return headingStyle
	}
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
