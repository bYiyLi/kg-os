//go:build lithograph_smoke

package mcpserver

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/bYiyLi/kg-os/internal/kernel"
)

func TestPhase39FullOntologyMaterializesAllDefinitionsWithoutPaginationQueries(t *testing.T) {
	rt := phase16Runtime(t)
	ctx := context.Background()
	overview, err := rt.Kernel.EvolutionOverview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var patch strings.Builder
	for i := 0; i < 102; i++ {
		alias := fmt.Sprintf("new:node-definition:page-%03d", i)
		body := fmt.Sprintf("name: \"PageDefinition%03d\"\nproperties:\n  - name: \"index\"\n    type: \"INTEGER\"\nconstraints: []\n", i)
		patch.WriteString(addMatrixPatch(alias, body))
	}
	written, err := rt.Kernel.PatchOntology(ctx, kernel.PatchRequest{
		BaseState: overview.State, Branch: "main", Patch: patch.String(),
	})
	if err != nil {
		t.Fatal(err)
	}
	builder := previewBuilder{kernel: rt.Kernel, maxItems: 200}
	snapshot, err := builder.snapshot(ctx, written.State)
	if err != nil || len(snapshot.definitions) != 102 {
		t.Fatalf("full Snapshot projection lost Definitions: %d %v", len(snapshot.definitions), err)
	}
	seen := make(map[string]bool, len(snapshot.definitions))
	for _, item := range snapshot.definitions {
		if seen[item.summary.Ref] {
			t.Fatalf("duplicate Definition projection: %s", item.summary.Ref)
		}
		seen[item.summary.Ref] = true
	}
	if len(seen) != 102 {
		t.Fatal("duplicate or missing Definition identities")
	}
	bounded := previewBuilder{kernel: rt.Kernel, maxItems: 100}
	if _, err := bounded.snapshot(ctx, written.State); err == nil || !strings.Contains(err.Error(), "RESOURCE_ERROR") {
		t.Fatalf("complete Snapshot escaped item budget: %v", err)
	}
	server, err := New(rt.Kernel, Options{Token: "phase39-pagination", PreviewMaxItems: 200})
	if err != nil {
		t.Fatal(err)
	}
	preview, err := server.preview(ctx, "administrator", PreviewInput{})
	if err != nil || preview.TotalLines < 102 {
		t.Fatalf("large but bounded Ontology view failed: %#v %v", preview, err)
	}
	if !strings.Contains(preview.Preview, "PageDefinition000") {
		t.Fatal("first Ontology Definition absent from complete view")
	}
	end := preview.TotalLines
	tail, err := server.preview(ctx, "administrator", PreviewInput{ViewRevision: preview.ViewRevision, Offset: end})
	if err != nil || tail.TotalLines != end || tail.LineCount != 0 {
		t.Fatalf("offset==totalLines lost pinned view semantics: %#v %v", tail, err)
	}
	t.Logf("real single-Snapshot Ontology: %d Definitions, %d Markdown lines", len(seen), end)
}
