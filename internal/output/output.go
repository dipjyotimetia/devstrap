// Package output renders core values without leaking provider implementation details.
package output

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/dipjyotimetia/devstrap/internal/core"
)

func RenderPlan(writer io.Writer, plan core.Plan, jsonOutput, color bool) error {
	plan.Sort()
	if jsonOutput {
		encoder := json.NewEncoder(writer)
		encoder.SetIndent("", "  ")
		return encoder.Encode(plan)
	}
	if len(plan.Changes) == 0 && len(plan.Diagnostics) == 0 {
		_, err := fmt.Fprintln(writer, "No changes required.")
		return err
	}
	for _, change := range plan.Changes {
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
