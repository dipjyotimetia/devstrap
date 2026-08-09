// Package core contains the stable, provider-neutral Devstrap data model.
package core

import (
	"fmt"
	"sort"
)

const JSONSchemaVersion = 1

// ExitCode is a process result with a documented meaning.
type ExitCode int

const (
	ExitOK          ExitCode = 0
	ExitInvalid     ExitCode = 2
	ExitApplyFailed ExitCode = 3
	ExitChanges     ExitCode = 4
	ExitCancelled   ExitCode = 5
	ExitUnsupported ExitCode = 6
)

type ResourceID struct{ Provider, Type, Name string }

func (id ResourceID) String() string { return fmt.Sprintf("%s.%s.%s", id.Provider, id.Type, id.Name) }

type State string

const (
	StateUnknown     State = "unknown"
	StatePresent     State = "present"
	StateAbsent      State = "absent"
	StateUnavailable State = "unavailable"
	StateError       State = "error"
)

type Action string

const (
	ActionNoop        Action = "noop"
	ActionCreate      Action = "create"
	ActionUpdate      Action = "update"
	ActionUnavailable Action = "unavailable"
)

type Resource struct {
	ID    ResourceID `json:"id"`
	State State      `json:"state"`
	Value string     `json:"value,omitempty"`
}

type Change struct {
	Resource  ResourceID   `json:"resource"`
	Action    Action       `json:"action"`
	Before    string       `json:"before,omitempty"`
	After     string       `json:"after,omitempty"`
	Message   string       `json:"message,omitempty"`
	DependsOn []ResourceID `json:"depends_on,omitempty"`
}

type DiagnosticStatus string

const (
	DiagnosticPass    DiagnosticStatus = "pass"
	DiagnosticWarning DiagnosticStatus = "warning"
	DiagnosticFail    DiagnosticStatus = "fail"
	DiagnosticInfo    DiagnosticStatus = "info"
)

// Diagnostic carries structured PRD fields while retaining Severity and Message
// for stable v0.1 provider and JSON compatibility.
type Diagnostic struct {
	ID          string           `json:"id,omitempty"`
	Provider    string           `json:"provider,omitempty"`
	Status      DiagnosticStatus `json:"status,omitempty"`
	Title       string           `json:"title,omitempty"`
	Description string           `json:"description,omitempty"`
	Remediation string           `json:"remediation,omitempty"`
	Severity    string           `json:"severity,omitempty"`
	Message     string           `json:"message,omitempty"`
}
type Summary struct {
	Create      int `json:"create,omitempty"`
	Update      int `json:"update,omitempty"`
	Noop        int `json:"noop,omitempty"`
	Unavailable int `json:"unavailable,omitempty"`
	Errors      int `json:"errors,omitempty"`
}
type Plan struct {
	SchemaVersion int          `json:"schema_version"`
	Changes       []Change     `json:"changes"`
	Diagnostics   []Diagnostic `json:"diagnostics,omitempty"`
	Summary       Summary      `json:"summary"`
}
type ApplyResult struct {
	Plan    Plan         `json:"plan"`
	Applied []ResourceID `json:"applied,omitempty"`
	Failed  []ResourceID `json:"failed,omitempty"`
	Skipped []ResourceID `json:"skipped,omitempty"`
}
type Platform struct{ OS, Arch string }

func (p *Plan) Sort() {
	sort.Slice(p.Changes, func(i, j int) bool {
		a, b := p.Changes[i].Resource, p.Changes[j].Resource
		if a.Provider != b.Provider {
			return a.Provider < b.Provider
		}
		if a.Type != b.Type {
			return a.Type < b.Type
		}
		return a.Name < b.Name
	})
	p.Summary = Summary{}
	for _, c := range p.Changes {
		switch c.Action {
		case ActionCreate:
			p.Summary.Create++
		case ActionUpdate:
			p.Summary.Update++
		case ActionNoop:
			p.Summary.Noop++
		case ActionUnavailable:
			p.Summary.Unavailable++
		}
	}
	for _, diagnostic := range p.Diagnostics {
		severity := diagnostic.Severity
		if severity == "" {
			severity = string(diagnostic.Status)
		}
		if severity == "error" || severity == string(DiagnosticFail) {
			p.Summary.Errors++
		}
	}
}

func (p Plan) HasChanges() bool {
	for _, c := range p.Changes {
		if c.Action == ActionCreate || c.Action == ActionUpdate {
			return true
		}
	}
	return false
}
