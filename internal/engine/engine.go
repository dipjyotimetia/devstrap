// Package engine plans and applies provider changes without rendering details.
package engine

import (
	"context"
	"fmt"
	"sort"
	"sync"

	"github.com/dipjyotimetia/devstrap/internal/core"
)

type Provider interface {
	Name() string
	Availability(context.Context) core.Diagnostic
	Detect(context.Context) ([]core.Resource, []core.Diagnostic, error)
	Plan(context.Context, []core.Resource) ([]core.Change, []core.Diagnostic, error)
	Apply(context.Context, core.Change) error
	Verify(context.Context, core.Change) error
}
type Registry struct{ providers map[string]Provider }

func NewRegistry() *Registry { return &Registry{providers: map[string]Provider{}} }
func (r *Registry) Register(provider Provider) error {
	if provider == nil || provider.Name() == "" {
		return fmt.Errorf("provider must have a name")
	}
	if _, exists := r.providers[provider.Name()]; exists {
		return fmt.Errorf("duplicate provider %q", provider.Name())
	}
	r.providers[provider.Name()] = provider
	return nil
}
func (r *Registry) Names() []string {
	names := make([]string, 0, len(r.providers))
	for name := range r.providers {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
func (r *Registry) Providers() []Provider {
	result := make([]Provider, 0, len(r.providers))
	for _, name := range r.Names() {
		result = append(result, r.providers[name])
	}
	return result
}

func BuildPlan(ctx context.Context, providers []Provider) core.Plan {
	plan := core.Plan{SchemaVersion: core.JSONSchemaVersion}
	for _, provider := range providers {
		if diagnostic := provider.Availability(ctx); diagnostic.Message != "" {
			plan.Diagnostics = append(plan.Diagnostics, diagnostic)
		}
		actual, diagnostics, err := provider.Detect(ctx)
		plan.Diagnostics = append(plan.Diagnostics, diagnostics...)
		if err != nil {
			plan.Diagnostics = append(plan.Diagnostics, core.Diagnostic{Provider: provider.Name(), Severity: "error", Message: err.Error()})
			continue
		}
		changes, diagnostics, err := provider.Plan(ctx, actual)
		plan.Diagnostics = append(plan.Diagnostics, diagnostics...)
		if err != nil {
			plan.Diagnostics = append(plan.Diagnostics, core.Diagnostic{Provider: provider.Name(), Severity: "error", Message: err.Error()})
			continue
		}
		plan.Changes = append(plan.Changes, changes...)
	}
	plan.Sort()
	return plan
}

type Node struct {
	ID        string
	DependsOn []string
	Serial    bool
	Run       func(context.Context) error
}
type ExecutionResult struct {
	Completed, Failed, Skipped []string
	Err                        error
}

// Execute runs dependency-ready work in deterministic bounded batches. A failed node blocks only its descendants.
func Execute(ctx context.Context, nodes []Node, parallelism int) ExecutionResult {
	if parallelism < 1 {
		parallelism = 4
	}
	byID := map[string]Node{}
	dependants := map[string][]string{}
	remaining := map[string]int{}
	for _, node := range nodes {
		if node.ID == "" || node.Run == nil {
			return ExecutionResult{Err: fmt.Errorf("invalid execution node")}
		}
		if _, exists := byID[node.ID]; exists {
			return ExecutionResult{Err: fmt.Errorf("duplicate node %q", node.ID)}
		}
		byID[node.ID] = node
		remaining[node.ID] = len(node.DependsOn)
	}
	for _, node := range nodes {
		for _, dependency := range node.DependsOn {
			if _, exists := byID[dependency]; !exists {
				return ExecutionResult{Err: fmt.Errorf("node %q depends on unknown %q", node.ID, dependency)}
			}
			dependants[dependency] = append(dependants[dependency], node.ID)
		}
	}
	ready := []string{}
	for id, count := range remaining {
		if count == 0 {
			ready = append(ready, id)
		}
	}
	sort.Strings(ready)
	status := map[string]string{}
	result := ExecutionResult{}
	for len(ready) > 0 {
		if err := ctx.Err(); err != nil {
			result.Err = err
			break
		}
		batch := ready
		ready = nil
		if byID[batch[0]].Serial {
			batch = batch[:1]
		} else {
			for i, id := range batch {
				if byID[id].Serial {
					batch = append(batch[:i], batch[i])
					break
				}
			}
			if len(batch) > parallelism {
				ready = append(ready, batch[parallelism:]...)
				batch = batch[:parallelism]
			}
		}
		outcomes := make(chan struct {
			id  string
			err error
		}, len(batch))
		var wg sync.WaitGroup
		for _, id := range batch {
			wg.Add(1)
			go func(id string) {
				defer wg.Done()
				outcomes <- struct {
					id  string
					err error
				}{id, byID[id].Run(ctx)}
			}(id)
		}
		wg.Wait()
		close(outcomes)
		for outcome := range outcomes {
			if outcome.err != nil {
				status[outcome.id] = "failed"
				result.Failed = append(result.Failed, outcome.id)
			} else {
				status[outcome.id] = "done"
				result.Completed = append(result.Completed, outcome.id)
			}
		}
		for _, doneID := range batch {
			for _, child := range dependants[doneID] {
				remaining[child]--
				if remaining[child] == 0 {
					failed := false
					for _, dep := range byID[child].DependsOn {
						if status[dep] != "done" {
							failed = true
							break
						}
					}
					if failed {
						status[child] = "skipped"
						result.Skipped = append(result.Skipped, child)
						for _, nested := range dependants[child] {
							remaining[nested]--
						}
					} else {
						ready = append(ready, child)
					}
				}
			}
		}
		sort.Strings(ready)
	}
	for id := range byID {
		if _, done := status[id]; !done && remaining[id] > 0 {
			return ExecutionResult{Err: fmt.Errorf("dependency cycle detected"), Completed: result.Completed, Failed: result.Failed, Skipped: result.Skipped}
		}
	}
	sort.Strings(result.Completed)
	sort.Strings(result.Failed)
	sort.Strings(result.Skipped)
	return result
}
