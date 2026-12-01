//go:build lithograph_smoke

package mcpserver

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"io"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/bYiyLi/kg-os/internal/kernel"
	"github.com/bYiyLi/kg-os/internal/lithograph"
	"github.com/bYiyLi/kg-os/internal/observability"
)

func TestPhase39SnapshotViewMatchesCanonicalKernelReads(t *testing.T) {
	rt := phase16Runtime(t)
	ctx := context.Background()
	base, err := rt.Kernel.EvolutionOverview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	patch := addMatrixPatch("new:domain:phase39-model",
		"name: \"Phase39Model\"\nincludes:\n  - \"new:node-definition:phase39-person\"\n  - \"new:node-definition:phase39-company\"\n  - \"new:domain:unicode-model\"\n") +
		addMatrixPatch("new:node-definition:phase39-person",
			"name: \"Phase39Person\"\nproperties:\n  - name: \"name\"\n    type: \"STRING\"\n    required: true\n    indexes:\n      - name: \"phase39_person_name_text\"\n        type: \"fulltext\"\nconstraints: []\n") +
		addMatrixPatch("new:node-definition:phase39-company",
			"name: \"Phase39Company\"\nproperties:\n  - name: \"name\"\n    type: \"STRING\"\nconstraints: []\n")
	patch += addMatrixPatch("new:domain:unicode-model", "name: \"领域\"\nincludes:\n  - \"new:domain:phase39-model\"\n  - \"new:node-definition:phase39-person\"\n")
	first, err := rt.Kernel.PatchOntology(ctx, kernel.PatchRequest{BaseState: base.State, Branch: "main", Patch: patch})
	if err != nil {
		t.Fatal(err)
	}
	relationship := addMatrixPatch("new:relationship-definition:phase39-knows",
		"name: \"Phase39Knows\"\nfrom: \"node:Phase39Person\"\nto: \"node:Phase39Company\"\nproperties:\n  - name: \"weight\"\n    type: \"FLOAT\"\nconstraints: []\n")
	written, err := rt.Kernel.PatchOntology(ctx, kernel.PatchRequest{BaseState: first.State, Branch: "main", Patch: relationship})
	if err != nil {
		t.Fatalf("create Relationship Definition: %v", err)
	}
	view, err := rt.Kernel.ReadOntologySnapshotView(ctx, written.State)
	if err != nil {
		t.Fatal(err)
	}
	if view.State != written.State || view.Commit.State != written.State || view.Commit.Consistency.Status != "valid" {
		t.Fatalf("Snapshot View was not pinned and validated: %#v", view)
	}
	if len(view.Domains) != 2 || len(view.Definitions) != 3 {
		t.Fatalf("unexpected full Snapshot projection: domains=%d definitions=%d", len(view.Domains), len(view.Definitions))
	}
	if view.Domains[0].Summary.Name != "领域" || view.Domains[1].Summary.Name != "Phase39Model" {
		t.Fatal("Domain order differs from canonical Ref ordering")
	}
	var relationshipSummary *kernel.Summary
	for index := range view.Definitions {
		if view.Definitions[index].Summary.Kind == kernel.KindRelationshipDefinition {
			relationshipSummary = &view.Definitions[index].Summary
		}
	}
	if relationshipSummary == nil || relationshipSummary.From == nil || relationshipSummary.To == nil ||
		*relationshipSummary.From != "node:Phase39Person" || *relationshipSummary.To != "node:Phase39Company" {
		t.Fatalf("Relationship Summary endpoints were not projected: %#v", relationshipSummary)
	}
	previewDefs := make([]previewDefinition, 0, len(view.Definitions))
	for _, item := range view.Definitions {
		previewDefs = append(previewDefs, previewDefinition{summary: item.Summary})
	}
	graph, graphErr := definitionGraph(previewDefs)
	if graphErr != nil || !strings.Contains(graph, "-->") {
		t.Fatalf("Snapshot Summary endpoints did not produce the Relationship graph: %s %v", graph, graphErr)
	}
	for _, item := range append(append([]kernel.OntologySnapshotObject(nil), view.Domains...), view.Definitions...) {
		ref := item.Summary.Ref
		value, readErr := rt.Kernel.ReadObjects(ctx, kernel.ObjectReadRequest{At: written.State, Refs: []string{ref}})
		if readErr != nil || value.State != written.State || len(value.Results) != 1 {
			t.Fatalf("public Object read failed for %s: %#v %v", ref, value, readErr)
		}
		text, textErr := rt.Kernel.ReadObjectTexts(ctx, kernel.ObjectReadRequest{At: written.State, Refs: []string{ref}})
		if textErr != nil || text.State != written.State || len(text.Results) != 1 {
			t.Fatalf("public canonical text read failed for %s: %#v %v", ref, text, textErr)
		}
		wantJSON, renderErr := kernel.RenderObjectJSON(item.Value)
		if renderErr != nil || !bytes.Equal(bytes.TrimSpace(value.Results[0].Value), bytes.TrimSpace(wantJSON)) {
			t.Fatalf("Snapshot Value differs from public Object read for %s: %v", ref, renderErr)
		}
		wantYAML, renderErr := kernel.RenderObjectYAML(item.Value)
		if renderErr != nil || text.Results[0].Body != string(wantYAML) {
			t.Fatalf("Snapshot canonical YAML differs from public read-text for %s: %v", ref, renderErr)
		}
		if item.Summary.Kind == kernel.KindDomain {
			domain, domainErr := rt.Kernel.ReadOntology(ctx, kernel.OntologyReadRequest{At: written.State, Refs: []string{ref}, Limit: 100})
			if domainErr != nil || domain.State != written.State || len(domain.Results) != 1 {
				t.Fatalf("public Domain read failed for %s: %#v %v", ref, domain, domainErr)
			}
			members := domain.Results[0].Items
			if len(members) != len(item.Members) {
				t.Fatalf("Domain member count differs for %s: snapshot=%d read=%d", ref, len(item.Members), len(members))
			}
			for index := range members {
				if !reflect.DeepEqual(members[index], item.Members[index]) {
					t.Fatalf("Domain member order/identity differs for %s: %#v != %#v", ref, item.Members, members)
				}
			}
		}
	}
	commit, err := rt.Kernel.EvolutionGet(ctx, kernel.EvolutionGetRequest{State: written.State})
	if err != nil || !reflect.DeepEqual(commit, view.Commit) {
		t.Fatalf("Snapshot Commit metadata differs from EvolutionGet: %#v %#v %v", view.Commit, commit, err)
	}
}

func TestPhase39PreviewFingerprintCacheEvictionAndBudgets(t *testing.T) {
	rt := phase16Runtime(t)
	ctx := context.Background()
	server, err := New(rt.Kernel, Options{Token: "preview-test-secret", PreviewCacheEntries: 2, PreviewCacheTTL: 10 * time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	initial, err := server.preview(ctx, "administrator", PreviewInput{})
	if err != nil || !strings.Contains(initial.Preview, "main") || initial.ViewRevision == "" {
		t.Fatalf("initial Branch preview unavailable: %#v %v", initial, err)
	}
	repeated, err := server.preview(ctx, "administrator", PreviewInput{})
	if err != nil || repeated.ViewRevision != initial.ViewRevision || repeated.Preview != initial.Preview {
		t.Fatalf("same immutable Head set did not hit cache: %#v %v", repeated, err)
	}
	overview, err := rt.Kernel.EvolutionOverview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rt.Kernel.EvolutionBranchCreate(ctx, kernel.BranchCreateRequest{Name: "secondary", From: overview.State}); err != nil {
		t.Fatal(err)
	}
	second, err := server.preview(ctx, "administrator", PreviewInput{})
	if err != nil || second.ViewRevision == initial.ViewRevision || !strings.Contains(second.Preview, "secondary") {
		t.Fatalf("new Branch set did not invalidate cache: %#v %v", second, err)
	}
	frozen, err := server.preview(ctx, "administrator", PreviewInput{ViewRevision: initial.ViewRevision})
	if err != nil || frozen.Preview != initial.Preview || frozen.TotalLines != initial.TotalLines {
		t.Fatalf("old ViewRevision was not frozen: %#v %v", frozen, err)
	}
	if _, err := server.preview(ctx, "other-principal", PreviewInput{ViewRevision: initial.ViewRevision}); err == nil {
		t.Fatal("Preview revision leaked across principals")
	}
	third, err := server.preview(ctx, "administrator", PreviewInput{})
	if err != nil || third.ViewRevision != second.ViewRevision {
		t.Fatalf("repeated new Head set did not reuse its cached revision: %#v %v", third, err)
	}
	if _, err := rt.Kernel.EvolutionBranchCreate(ctx, kernel.BranchCreateRequest{Name: "tertiary", From: overview.State}); err != nil {
		t.Fatal(err)
	}
	fourth, err := server.preview(ctx, "administrator", PreviewInput{})
	if err != nil || fourth.ViewRevision == second.ViewRevision || !strings.Contains(fourth.Preview, "tertiary") {
		t.Fatalf("additional Branch did not create a new cached view: %#v %v", fourth, err)
	}
	if _, err := server.preview(ctx, "administrator", PreviewInput{ViewRevision: initial.ViewRevision}); err == nil {
		t.Fatal("evicted Preview revision remained reachable")
	}
	if current, err := server.preview(ctx, "administrator", PreviewInput{ViewRevision: second.ViewRevision}); err != nil || current.TotalLines != second.TotalLines {
		t.Fatalf("non-evicted frozen view changed: %v", err)
	}
	pinned, err := readPreviewHeads(ctx, rt.Kernel)
	if err != nil {
		t.Fatal(err)
	}
	patch := addMatrixPatch("new:domain:preview-budget",
		"name: \"Budgeted\"\nincludes:\n  - \"new:node-definition:preview-budget\"\n") +
		addMatrixPatch("new:node-definition:preview-budget",
			"name: \"BudgetedItem\"\nproperties:\n  - name: \"title\"\n    type: \"STRING\"\nconstraints: []\n")
	if _, err := rt.Kernel.PatchOntology(ctx, kernel.PatchRequest{BaseState: overview.State, Branch: "main", Patch: patch}); err != nil {
		t.Fatal(err)
	}
	oldLines, err := renderPreview(ctx, rt.Kernel, 50000, pinned)
	if err != nil || len(oldLines) != fourth.TotalLines || strings.Join(oldLines[:fourth.LineCount], "\n")+"\n" != fourth.Preview {
		t.Fatalf("Branch movement altered a pinned render: %v", err)
	}
	constrained, err := New(rt.Kernel, Options{Token: "budget-test-secret", PreviewMaxItems: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := constrained.preview(ctx, "administrator", PreviewInput{}); err == nil || !strings.Contains(err.Error(), "RESOURCE_ERROR") {
		t.Fatalf("oversized Ontology returned a partial Preview instead of resource error: %v", err)
	}
	unconstrained, err := server.preview(ctx, "administrator", PreviewInput{})
	if err != nil || unconstrained.ViewRevision == fourth.ViewRevision || !strings.Contains(unconstrained.Preview, "Budgeted") {
		t.Fatalf("complete Ontology not visible with suitable budget: %#v %v", unconstrained, err)
	}
	old, err := server.preview(ctx, "administrator", PreviewInput{ViewRevision: fourth.ViewRevision})
	if err != nil || old.Preview != fourth.Preview {
		t.Fatalf("old revision changed after a Head update: %v", err)
	}
	if _, err := rt.Kernel.EvolutionBranchDelete(ctx, kernel.BranchDeleteRequest{Name: "tertiary"}); err != nil {
		t.Fatal(err)
	}
	afterDelete, err := server.preview(ctx, "administrator", PreviewInput{})
	if err != nil || afterDelete.ViewRevision == unconstrained.ViewRevision || strings.Contains(afterDelete.Preview, "tertiary") {
		t.Fatalf("deleted Branch remained visible: %#v %v", afterDelete, err)
	}
}

func TestPhase39PreviewFingerprintCacheExpires(t *testing.T) {
	rt := phase16Runtime(t)
	ctx := context.Background()
	server, err := New(rt.Kernel, Options{Token: "preview-ttl-secret", PreviewCacheEntries: 2, PreviewCacheTTL: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	first, err := server.preview(ctx, "administrator", PreviewInput{})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(1100 * time.Millisecond)
	second, err := server.preview(ctx, "administrator", PreviewInput{})
	if err != nil || second.ViewRevision == first.ViewRevision {
		t.Fatalf("expired fingerprint cache was reused: first=%s second=%s err=%v", first.ViewRevision, second.ViewRevision, err)
	}
	if _, err := server.preview(ctx, "administrator", PreviewInput{ViewRevision: first.ViewRevision}); err == nil || !strings.Contains(err.Error(), "VIEW_EXPIRED") {
		t.Fatalf("expired ViewRevision remained reachable: %v", err)
	}
	repeated, err := server.preview(ctx, "administrator", PreviewInput{})
	if err != nil || repeated.ViewRevision != second.ViewRevision {
		t.Fatalf("fresh fingerprint cache did not hit: %#v %v", repeated, err)
	}
}

func containsSummaryRef(items []kernel.Summary, ref string) bool {
	for _, item := range items {
		if item.Ref == ref {
			return true
		}
	}
	return false
}

func TestPhase39PreviewQueryCountIsIndependentOfOntologySizeAndWarmCacheSkipsProjection(t *testing.T) {
	smallRuntime := phase16Runtime(t)
	largeRuntime := phase16Runtime(t)
	ctx := context.Background()
	smallOverview, err := smallRuntime.Kernel.EvolutionOverview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	largeOverview, err := largeRuntime.Kernel.EvolutionOverview(ctx)
	if err != nil {
		t.Fatal(err)
	}

	var patch strings.Builder
	for i := 0; i < 102; i++ {
		alias := fmt.Sprintf("new:node-definition:trace-%03d", i)
		body := fmt.Sprintf("name: \"TraceDefinition%03d\"\nproperties:\n  - name: \"value\"\n    type: \"STRING\"\nconstraints: []\n", i)
		patch.WriteString(addMatrixPatch(alias, body))
	}
	patch.WriteString(addMatrixPatch("new:relationship-definition:trace-related",
		"name: \"TraceRelated\"\nfrom: \"new:node-definition:trace-000\"\nto: \"new:node-definition:trace-001\"\nproperties:\n  - name: \"weight\"\n    type: \"FLOAT\"\nconstraints: []\n"))
	ranges := [][2]int{{0, 20}, {10, 30}, {30, 50}, {50, 70}, {70, 90}, {90, 101}}
	for domainIndex, bounds := range ranges {
		body := fmt.Sprintf("name: \"TraceDomain%02d\"\nincludes:\n", domainIndex)
		for index := bounds[0]; index < bounds[1]; index++ {
			body += fmt.Sprintf("  - \"new:node-definition:trace-%03d\"\n", index)
		}
		if domainIndex == 0 {
			body += "  - \"new:relationship-definition:trace-related\"\n"
			body += "  - \"new:domain:trace-root\"\n"
		}
		alias := fmt.Sprintf("new:domain:trace-domain-%02d", domainIndex)
		patch.WriteString(addMatrixPatch(alias, body))
	}
	var rootBody strings.Builder
	rootBody.WriteString("name: \"TraceRoot\"\nincludes:\n")
	for domainIndex := range ranges {
		rootBody.WriteString(fmt.Sprintf("  - \"new:domain:trace-domain-%02d\"\n", domainIndex))
	}
	patch.WriteString(addMatrixPatch("new:domain:trace-root", rootBody.String()))
	written, err := largeRuntime.Kernel.PatchOntology(ctx, kernel.PatchRequest{
		BaseState: largeOverview.State, Branch: "main", Patch: patch.String(),
	})
	if err != nil {
		t.Fatalf("create large multi-Domain Ontology: %v", err)
	}
	largeSnapshot, err := largeRuntime.Kernel.ReadOntologySnapshotView(ctx, written.State)
	if err != nil {
		t.Fatalf("read large Snapshot projection: %v", err)
	}
	if len(largeSnapshot.Domains) != 7 || len(largeSnapshot.Definitions) != 103 {
		t.Fatalf("large Snapshot projection lost Domain/Definition items: domains=%d definitions=%d", len(largeSnapshot.Domains), len(largeSnapshot.Definitions))
	}
	var cycleDomain, rootDomain *kernel.OntologySnapshotObject
	var relationshipSummary *kernel.Summary
	for index := range largeSnapshot.Domains {
		item := &largeSnapshot.Domains[index]
		if item.Summary.Name == "TraceDomain00" {
			cycleDomain = item
		}
		if item.Summary.Name == "TraceRoot" {
			rootDomain = item
		}
	}
	for index := range largeSnapshot.Definitions {
		if largeSnapshot.Definitions[index].Summary.Kind == kernel.KindRelationshipDefinition {
			relationshipSummary = &largeSnapshot.Definitions[index].Summary
		}
	}
	if cycleDomain == nil || rootDomain == nil || relationshipSummary == nil || relationshipSummary.From == nil || relationshipSummary.To == nil ||
		*relationshipSummary.From != "node:TraceDefinition000" || *relationshipSummary.To != "node:TraceDefinition001" {
		t.Fatalf("cyclic Domain or Relationship endpoints were not projected: cycle=%#v root=%#v relation=%#v", cycleDomain, rootDomain, relationshipSummary)
	}
	if !containsSummaryRef(cycleDomain.Members, "domain:TraceRoot") || len(rootDomain.Members) != 6 {
		t.Fatalf("Domain cycle/membership was not preserved: cycle=%#v root=%#v", cycleDomain.Members, rootDomain.Members)
	}
	parentCount := 0
	for _, domain := range largeSnapshot.Domains {
		if containsSummaryRef(domain.Members, "node:TraceDefinition010") {
			parentCount++
		}
	}
	if parentCount != 2 {
		t.Fatalf("multi-parent Definition membership was lost: parents=%d", parentCount)
	}
	unclassifiedFound, unclassifiedMember := false, false
	for _, definition := range largeSnapshot.Definitions {
		if definition.Summary.Name == "TraceDefinition101" {
			unclassifiedFound = true
		}
	}
	for _, domain := range largeSnapshot.Domains {
		if containsSummaryRef(domain.Members, "node:TraceDefinition101") {
			unclassifiedMember = true
		}
	}
	if !unclassifiedFound || unclassifiedMember {
		t.Fatalf("unclassified Definition was not retained outside Domain membership: found=%t member=%t", unclassifiedFound, unclassifiedMember)
	}
	if _, err := smallRuntime.Kernel.EvolutionBranchCreate(ctx, kernel.BranchCreateRequest{Name: "same-head", From: smallOverview.State}); err != nil {
		t.Fatal(err)
	}
	if _, err := largeRuntime.Kernel.EvolutionBranchCreate(ctx, kernel.BranchCreateRequest{Name: "same-head", From: written.State}); err != nil {
		t.Fatal(err)
	}
	smallServer, err := New(smallRuntime.Kernel, Options{Token: "phase39-small-secret", PreviewCacheEntries: 4, PreviewCacheTTL: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	largeServer, err := New(largeRuntime.Kernel, Options{Token: "phase39-large-secret", PreviewCacheEntries: 4, PreviewCacheTTL: time.Minute})
	if err != nil {
		t.Fatal(err)
	}

	diagnosticRoot := filepath.Join(t.TempDir(), "observability")
	store, err := observability.OpenStore(diagnosticRoot, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	observer, err := observability.New(io.Discard, "ERROR")
	if err != nil {
		_ = store.Close(context.Background())
		t.Fatal(err)
	}
	observer.AttachStore(store)
	observerClosed := false
	t.Cleanup(func() {
		if !observerClosed {
			closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = observer.Close(closeCtx)
		}
	})
	requestCtx, requestID, err := observability.WithRequest(ctx, observer)
	if err != nil {
		t.Fatal(err)
	}
	limit := 500
	smallStarted := time.Now()
	smallView, err := smallServer.preview(requestCtx, "administrator", PreviewInput{Limit: &limit})
	smallElapsed := time.Since(smallStarted)
	if err != nil {
		t.Fatal(err)
	}
	largeStarted := time.Now()
	largeView, err := largeServer.preview(requestCtx, "administrator", PreviewInput{Limit: &limit})
	largeElapsed := time.Since(largeStarted)
	if err != nil {
		t.Fatal(err)
	}
	if largeView.TotalLines <= smallView.TotalLines || !strings.Contains(largeView.Preview, "-->") {
		t.Fatalf("large Snapshot projection did not render the full Ontology: small=%d large=%d", smallView.TotalLines, largeView.TotalLines)
	}
	warmStarted := time.Now()
	warmView, err := largeServer.preview(requestCtx, "administrator", PreviewInput{Limit: &limit})
	warmElapsed := time.Since(warmStarted)
	if err != nil || warmView.ViewRevision != largeView.ViewRevision || warmView.Preview != largeView.Preview {
		t.Fatalf("warm cache did not reuse the same immutable view: cold=%s warm=%s err=%v", largeView.ViewRevision, warmView.ViewRevision, err)
	}
	closeCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := observer.Close(closeCtx); err != nil {
		t.Fatalf("flush diagnostic spans: %v", err)
	}
	observerClosed = true
	if store.Dropped() != 0 {
		t.Fatalf("trace lost %d diagnostic events", store.Dropped())
	}
	db, err := sql.Open("sqlite3", filepath.Join(diagnosticRoot, "observability.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.Query("SELECT operation_id FROM spans WHERE request_id = ? AND name = ? ORDER BY started_at", requestID, "kernel.ontology.snapshot_view")
	if err != nil {
		t.Fatal(err)
	}
	var operationIDs []string
	for rows.Next() {
		var operationID string
		if err := rows.Scan(&operationID); err != nil {
			_ = rows.Close()
			t.Fatal(err)
		}
		operationIDs = append(operationIDs, operationID)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		t.Fatal(err)
	}
	if err := rows.Close(); err != nil {
		t.Fatal(err)
	}
	if len(operationIDs) != 2 {
		t.Fatalf("expected one projection for each unique Commit and no warm-cache projection, observed %d", len(operationIDs))
	}
	callCounts := make([]int, 0, len(operationIDs))
	for _, operationID := range operationIDs {
		var count int
		if err := db.QueryRow("SELECT COUNT(*) FROM spans WHERE request_id = ? AND operation_id = ? AND name = ?", requestID, operationID, "lithograph.execute").Scan(&count); err != nil {
			t.Fatal(err)
		}
		callCounts = append(callCounts, count)
	}
	if callCounts[0] != 13 || callCounts[1] != callCounts[0] {
		t.Fatalf("expected one metadata query plus six resolved decoder queries per unique State: small=%d large=%d", callCounts[0], callCounts[1])
	}
	t.Logf("small Ontology: %d lines / %d Lithograph calls / %s; 102 Definitions + 1 Relationship + 7 cyclic Domains: %d lines / %d Lithograph calls / %s; warm cache: %s; unique Commit projections: 2",
		smallView.TotalLines, callCounts[0], smallElapsed, largeView.TotalLines, callCounts[1], largeElapsed, warmElapsed)
}

// A raw Graph operation may publish a State outside the KG OS Ontology
// profile. Overview must fail as a whole, never cache an incomplete model.
func TestPhase39InvalidSnapshotNeverPublishesPreview(t *testing.T) {
	rt := phase16Runtime(t)
	ctx := context.Background()
	base, err := rt.Kernel.EvolutionOverview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	patch := addMatrixPatch("new:node-definition:invalid-fixture", "name: InvalidFixture\nproperties:\n  - name: value\n    type: STRING\nconstraints: []\n")
	written, err := rt.Kernel.PatchOntology(ctx, kernel.PatchRequest{BaseState: base.State, Branch: "main", Patch: patch})
	if err != nil {
		t.Fatal(err)
	}
	srv, err := New(rt.Kernel, Options{Token: "phase39-invalid-fixture", PreviewCacheEntries: 4})
	if err != nil {
		t.Fatal(err)
	}
	first, err := srv.preview(ctx, "admin", PreviewInput{})
	if err != nil || first.ViewRevision == "" {
		t.Fatalf("valid view: %v", err)
	}
	if _, err := rt.Database.Execute(ctx, lithograph.ExecuteRequest{
		Branch: "main",
		Cypher: "MATCH (d:__kgos_definition_binding) WHERE d.__kgos_name='InvalidFixture' DETACH DELETE d FINISH",
	}); err != nil {
		t.Fatal(err)
	}
	bad, err := rt.Database.ResolveState(ctx, "branch/main")
	if err != nil || bad == written.State {
		t.Fatalf("invalid fixture did not change State: %s %v", bad, err)
	}
	if _, err := rt.Kernel.ReadOntologySnapshotView(ctx, bad); err == nil || kernel.AsPublicError(err).Code != kernel.CodeConsistency {
		t.Fatalf("invalid Snapshot accepted or wrongly classified: %v", err)
	}
	for attempt := 0; attempt < 2; attempt++ {
		if _, err := srv.preview(ctx, "admin", PreviewInput{}); err == nil {
			t.Fatal("invalid State rendered a partial Overview")
		}
	}
	if len(srv.previewCache.entries) != 1 || len(srv.previewCache.byFingerprint) != 1 || len(srv.previewCache.builds) != 0 {
		t.Fatal("invalid State left a partial cached view or pending build")
	}
	frozen, err := srv.preview(ctx, "admin", PreviewInput{ViewRevision: first.ViewRevision})
	if err != nil || frozen.Preview != first.Preview {
		t.Fatalf("invalid current Head altered the old frozen view: %v", err)
	}
}
