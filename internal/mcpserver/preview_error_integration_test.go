//go:build lithograph_smoke

package mcpserver

import (
	"context"
	"strings"
	"testing"
)

func TestPhase39PreviewRejectsStaleAndMalformedPinnedData(t *testing.T) {
	rt := phase16Runtime(t)
	ctx := context.Background()
	overview, err := rt.Kernel.EvolutionOverview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	b := previewBuilder{kernel: rt.Kernel, maxItems: 3}
	if _, err = b.snapshot(ctx, "branch/main"); err == nil || !strings.Contains(err.Error(), "RESOURCE_ERROR") {
		t.Fatalf("a moving Branch ref was incorrectly used as a pinned Commit: %v", err)
	}
	for _, badState := range []string{"commit/not-hex", "branch/nonexistent"} {
		if _, err := b.snapshot(ctx, badState); err == nil {
			t.Errorf("accepted nonexistent/invalid Ontology pin %s", badState)
		}
	}
	if _, err := b.snapshot(ctx, "commit/not-hex"); err == nil {
		t.Fatal("stale Commit should not render authoritative Preview")
	}
	empty, err := b.snapshot(ctx, overview.State)
	if err != nil || len(empty.domains) != 0 || len(empty.definitions) != 0 {
		t.Fatalf("empty Ontology Snapshot should remain readable: %#v %v", empty, err)
	}
	view, err := rt.Kernel.ReadOntologySnapshotView(ctx, overview.State)
	if err != nil || view.State != overview.State || view.Commit.State != overview.State || view.Commit.Consistency.Status != "valid" {
		t.Fatalf("empty Snapshot projection was not pinned and validated: %#v %v", view, err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := b.snapshot(cancelled, overview.State); err == nil {
		t.Fatal("cancelled Snapshot projection returned a partial result")
	}
	if _, err := rt.Kernel.ReadOntologySnapshotView(ctx, "branch/main"); err == nil {
		t.Fatal("mutable Branch ref accepted by immutable Snapshot projection")
	}
	if _, err := rt.Kernel.ReadOntologySnapshotView(ctx, "commit/not-hex"); err == nil {
		t.Fatal("malformed Commit ref accepted by Snapshot projection")
	}
}
