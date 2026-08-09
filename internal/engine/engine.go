// Package engine plans and applies provider changes without rendering details.
package engine

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/dipjyotimetia/devstrap/internal/core"
	"github.com/dipjyotimetia/devstrap/internal/logging"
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
	logger := logging.FromContext(ctx)
	started := time.Now()
	logger.Debug("plan_started", "provider_count", len(providers))
	plan := core.Plan{SchemaVersion: core.JSONSchemaVersion}
	for _, provider := range providers {
		if diagnostic := provider.Availability(ctx); diagnostic.Message != "" {
			plan.Diagnostics = append(plan.Diagnostics, diagnostic)
			if diagnostic.Severity == "error" {
				logger.Warn("provider_unavailable", "provider", provider.Name())
				continue
			}
		}
		actual, diagnostics, err := provider.Detect(ctx)
		plan.Diagnostics = append(plan.Diagnostics, diagnostics...)
		if err != nil {
			logger.Warn("provider_detect_failed", "provider", provider.Name())
			plan.Diagnostics = append(plan.Diagnostics, core.Diagnostic{Provider: provider.Name(), Severity: "error", Message: err.Error()})
			continue
		}
		changes, diagnostics, err := provider.Plan(ctx, actual)
		plan.Diagnostics = append(plan.Diagnostics, diagnostics...)
		if err != nil {
			logger.Warn("provider_plan_failed", "provider", provider.Name())
			plan.Diagnostics = append(plan.Diagnostics, core.Diagnostic{Provider: provider.Name(), Severity: "error", Message: err.Error()})
			continue
		}
		plan.Changes = append(plan.Changes, changes...)
	}
	plan.Sort()
	logger.Info("plan_finished", "change_count", len(plan.Changes), "diagnostic_count", len(plan.Diagnostics), "duration_ms", time.Since(started).Milliseconds())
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
	Errors                     map[string]error
	Err                        error
}

// Execute runs dependency-ready work in deterministic bounded batches. A failed node blocks only its descendants.
func Execute(ctx context.Context, nodes []Node, parallelism int) ExecutionResult {
	logger := logging.FromContext(ctx)
	started := time.Now()
	logger.Debug("execution_started", "node_count", len(nodes), "parallelism", parallelism)
	if parallelism < 1 {
		parallelism = 4
	}
	byID, dependants, remaining := map[string]Node{}, map[string][]string{}, map[string]int{}
	for _, node := range nodes {
		if node.ID == "" || node.Run == nil {
			return ExecutionResult{Err: fmt.Errorf("invalid execution node")}
		}
		if _, exists := byID[node.ID]; exists {
			return ExecutionResult{Err: fmt.Errorf("duplicate node %q", node.ID)}
		}
		byID[node.ID], remaining[node.ID] = node, len(node.DependsOn)
	}
	for _, node := range nodes {
		for _, dependency := range node.DependsOn {
			if _, exists := byID[dependency]; !exists {
				return ExecutionResult{Err: fmt.Errorf("node %q depends on unknown %q", node.ID, dependency)}
			}
			dependants[dependency] = append(dependants[dependency], node.ID)
		}
	}
	status, result := map[string]string{}, ExecutionResult{Errors: map[string]error{}}
	ready := []string{}
	for id, count := range remaining {
		if count == 0 {
			ready = append(ready, id)
			status[id] = "queued"
		}
	}
	sort.Strings(ready)
	for len(ready) > 0 {
		if err := ctx.Err(); err != nil {
			result.Err = err
			break
		}
		batch := []string{}
		serialIndex := -1
		for i, id := range ready {
			if byID[id].Serial {
				serialIndex = i
				break
			}
		}
		if serialIndex >= 0 {
			batch = append(batch, ready[serialIndex])
			ready = append(ready[:serialIndex], ready[serialIndex+1:]...)
		} else {
			count := parallelism
			if count > len(ready) {
				count = len(ready)
			}
			batch = append(batch, ready[:count]...)
			ready = ready[count:]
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
				result.Errors[outcome.id] = outcome.err
			} else {
				status[outcome.id] = "done"
				result.Completed = append(result.Completed, outcome.id)
			}
		}
		for _, doneID := range batch {
			for _, child := range dependants[doneID] {
				remaining[child]--
			}
		}
		for progressed := true; progressed; {
			progressed = false
			ids := make([]string, 0, len(byID))
			for id := range byID {
				ids = append(ids, id)
			}
			sort.Strings(ids)
			for _, id := range ids {
				if _, settled := status[id]; settled || remaining[id] != 0 {
					continue
				}
				failed := false
				for _, dependency := range byID[id].DependsOn {
					if status[dependency] != "done" {
						failed = true
						break
					}
				}
				if failed {
					status[id] = "skipped"
					result.Skipped = append(result.Skipped, id)
					for _, child := range dependants[id] {
						remaining[child]--
					}
				} else {
					status[id] = "queued"
					ready = append(ready, id)
				}
				progressed = true
			}
		}
		sort.Strings(ready)
	}
	for id := range byID {
		if _, settled := status[id]; !settled && remaining[id] > 0 {
			logger.Error("execution_failed", "reason", "dependency_cycle", "duration_ms", time.Since(started).Milliseconds())
			return ExecutionResult{Err: fmt.Errorf("dependency cycle detected"), Completed: result.Completed, Failed: result.Failed, Skipped: result.Skipped}
		}
	}
	sort.Strings(result.Completed)
	sort.Strings(result.Failed)
	sort.Strings(result.Skipped)
	logger.Info("execution_finished", "completed_count", len(result.Completed), "failed_count", len(result.Failed), "skipped_count", len(result.Skipped), "duration_ms", time.Since(started).Milliseconds())
	return result
}
