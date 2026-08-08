package engine

import (
	"bytes"
	"context"
	"log/slog"
	"reflect"
	"strings"
	"testing"

	"github.com/dipjyotimetia/devstrap/internal/core"
	"github.com/dipjyotimetia/devstrap/internal/logging"
)

func TestRegistryIsDeterministicAndRejectsDuplicates(t *testing.T) {
	r := NewRegistry()
	if err := r.Register(fakeProvider{name: "z"}); err != nil {
		t.Fatal(err)
	}
	if err := r.Register(fakeProvider{name: "a"}); err != nil {
		t.Fatal(err)
	}
	if err := r.Register(fakeProvider{name: "a"}); err == nil {
		t.Fatal("expected duplicate error")
	}
	if got := r.Names(); !reflect.DeepEqual(got, []string{"a", "z"}) {
		t.Fatalf("names = %v", got)
	}
}

func TestDAGSkipsDependantsButContinuesIndependentNodes(t *testing.T) {
	var completed []string
	nodes := []Node{
		{ID: "a", Run: func(context.Context) error { return assertErr{} }},
		{ID: "b", DependsOn: []string{"a"}, Run: func(context.Context) error { completed = append(completed, "b"); return nil }},
		{ID: "c", Run: func(context.Context) error { completed = append(completed, "c"); return nil }},
		{ID: "d", DependsOn: []string{"b"}, Run: func(context.Context) error { completed = append(completed, "d"); return nil }},
	}
	result := Execute(context.Background(), nodes, 1)
	if len(result.Failed) != 1 || result.Failed[0] != "a" {
		t.Fatalf("failed=%v", result.Failed)
	}
	if !reflect.DeepEqual(result.Skipped, []string{"b", "d"}) {
		t.Fatalf("skipped=%v", result.Skipped)
	}
	if !reflect.DeepEqual(completed, []string{"c"}) {
		t.Fatalf("completed=%v", completed)
	}
}

func TestDAGRejectsCycles(t *testing.T) {
	result := Execute(context.Background(), []Node{{ID: "a", DependsOn: []string{"b"}}, {ID: "b", DependsOn: []string{"a"}}}, 1)
	if result.Err == nil {
		t.Fatal("expected cycle error")
	}
}

func TestBuildPlanEmitsSummaryThroughContextLogger(t *testing.T) {
	var output bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&output, &slog.HandlerOptions{Level: slog.LevelInfo}))
	BuildPlan(logging.WithLogger(context.Background(), logger), []Provider{fakeProvider{name: "safe"}})
	if got := output.String(); !strings.Contains(got, `"msg":"plan_finished"`) || !strings.Contains(got, `"change_count"`) || strings.Contains(got, "secret") {
		t.Fatalf("unexpected log: %s", got)
	}
}

type assertErr struct{}

func (assertErr) Error() string { return "expected" }

type fakeProvider struct{ name string }

func (f fakeProvider) Name() string                                 { return f.name }
func (f fakeProvider) Availability(context.Context) core.Diagnostic { return core.Diagnostic{} }
func (f fakeProvider) Detect(context.Context) ([]core.Resource, []core.Diagnostic, error) {
	return nil, nil, nil
}
func (f fakeProvider) Plan(context.Context, []core.Resource) ([]core.Change, []core.Diagnostic, error) {
	return nil, nil, nil
}
func (f fakeProvider) Apply(context.Context, core.Change) error  { return nil }
func (f fakeProvider) Verify(context.Context, core.Change) error { return nil }
