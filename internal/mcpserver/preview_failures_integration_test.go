//go:build lithograph_smoke

package mcpserver

import (
	"context"
	"strings"
	"testing"

	"github.com/bYiyLi/kg-os/internal/kernel"
)

// Failures while reading a pinned Snapshot must propagate rather than
// silently rendering a valid-looking but incomplete Ontology document.
func TestPhase39PreviewPinnedSnapshotFailuresAndNoPartialResults(t *testing.T) {
	rt := phase16Runtime(t)
	ctx := context.Background()
	overview, err := rt.Kernel.EvolutionOverview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	builder := previewBuilder{kernel: rt.Kernel, maxItems: 8}
	if _, err := builder.snapshot(ctx, "branch/main"); err == nil || !strings.Contains(err.Error(), "RESOURCE_ERROR") {
		t.Fatalf("mutable Head accepted: %v", err)
	}
	for _, badState := range []string{"commit/not-hex", "commit/" + strings.Repeat("0", 64)} {
		if _, err := builder.snapshot(ctx, badState); err == nil {
			t.Errorf("accepted invalid/nonexistent immutable Commit %s", badState)
		}
	}
	current, err := builder.snapshot(ctx, overview.State)
	if err != nil {
		t.Fatalf("valid Snapshot rejected: %v", err)
	}
	if current.commit.State != overview.State || current.head != overview.State {
		t.Fatal("pinned snapshot not the requested State")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := builder.snapshot(cancelled, overview.State); err == nil {
		t.Fatal("cancelled Snapshot request yielded partial result")
	}
	service, err := New(rt.Kernel, Options{Token: "auth-for-preview-failure", PreviewMaxItems: 1})
	if err != nil {
		t.Fatal(err)
	}
	badLimit := -1
	if _, err := service.preview(ctx, "principal", PreviewInput{Limit: &badLimit}); err == nil {
		t.Fatal("invalid line range was accepted")
	}
	if _, err := service.preview(cancelled, "principal", PreviewInput{}); err == nil {
		t.Fatal("cancelled Preview returned incomplete document")
	}
	root, err := rt.Kernel.EvolutionBranchCreate(ctx, kernel.BranchCreateRequest{
		Name: "test-failed-read-scope", From: overview.State,
	})
	if err != nil || root.Name == "" {
		t.Fatalf("failed to create isolated Branch: %v", err)
	}
}

func TestPhase39PreviewSourceBudgetFailsBeforeMaterializingDocument(t *testing.T) {
	rt := phase16Runtime(t)
	ctx := context.Background()
	before, err := rt.Kernel.EvolutionOverview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	patch := addMatrixPatch("new:node-definition:source-budget",
		"name: \"SourceBudgeted\"\nproperties:\n  - name: \"title\"\n    type: \"STRING\"\nconstraints: []\n")
	if _, err := rt.Kernel.PatchOntology(ctx, kernel.PatchRequest{
		BaseState: before.State, Branch: "main", Patch: patch,
	}); err != nil {
		t.Fatal(err)
	}
	after, err := rt.Kernel.EvolutionOverview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	builder := previewBuilder{kernel: rt.Kernel, maxItems: 100}
	snapshot, err := builder.snapshot(ctx, after.State)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, item := range snapshot.definitions {
		if item.summary.Name == "SourceBudgeted" {
			found = true
			if item.body == "" || item.sourceBytes <= 0 {
				t.Fatal("Snapshot projection omitted canonical body or source size")
			}
		}
	}
	if !found {
		t.Fatal("test Ontology Definition was not materialized")
	}
	earlyBudget := 8
	earlyBuilder := previewBuilder{kernel: rt.Kernel, maxItems: 100, remainingBytes: &earlyBudget}
	if _, err := earlyBuilder.snapshot(ctx, after.State); err == nil || !strings.Contains(err.Error(), "RESOURCE_ERROR") {
		t.Fatalf("Snapshot materialization exceeded source budget without early failure: %v", err)
	}
	if earlyBudget != 8 {
		t.Fatalf("failed materialization consumed caller budget: %d", earlyBudget)
	}
	budget := 8
	limited := previewBuilder{remainingBytes: &budget}
	if err := limited.consumeSourceBudget(snapshot); err == nil || !strings.Contains(err.Error(), "RESOURCE_ERROR") {
		t.Fatalf("canonical source oversized for budget, got %v", err)
	}
	budget = maxMarkdownBytes
	limited.remainingBytes = &budget
	if err := limited.consumeSourceBudget(snapshot); err != nil || budget >= maxMarkdownBytes {
		t.Fatalf("valid canonical source was not charged within the budget: remaining=%d err=%v", budget, err)
	}
}
