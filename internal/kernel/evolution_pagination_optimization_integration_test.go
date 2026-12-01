//go:build lithograph_smoke

package kernel_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/bYiyLi/kg-os/internal/kernel"
	"github.com/bYiyLi/kg-os/internal/lithograph"
)

func TestEvolutionCompactFrontierContinuesLegacyDiffAndHistory(t *testing.T) {
	root := t.TempDir()
	writeKernelIntegrationConfig(t, root)
	ctx := context.Background()
	runtime, err := openKernelIntegrationRuntime(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer runtime.Close()
	before, err := runtime.Database.ResolveState(ctx, "branch/main")
	if err != nil {
		t.Fatal(err)
	}
	_, err = runtime.Database.Execute(ctx, lithograph.ExecuteRequest{
		Branch: "main", Cypher: "UNWIND range(1, 24) AS i CREATE (n:Frontier {number:i, body:$body})",
		Params: map[string]any{"body": strings.Repeat("long document ", 400)},
	})
	if err != nil {
		t.Fatal(err)
	}
	after, err := runtime.Database.ResolveState(ctx, "branch/main")
	if err != nil {
		t.Fatal(err)
	}
	first, err := runtime.Kernel.EvolutionDiff(ctx, kernel.EvolutionDiffRequest{Before: before, After: after, Scope: "knowledge", Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Items) != 1 || first.Cursor == "" {
		t.Fatalf("first Diff = %#v", first)
	}
	if len(first.Cursor) > 1400 {
		t.Fatalf("compact cursor unexpectedly contains body: %d bytes", len(first.Cursor))
	}
	legacy := legacyEvolutionFrontier(t, first.Cursor, first.Items[0])
	if len(legacy) < len(first.Cursor)+4000 {
		t.Fatal("legacy fixture did not embed the long public change")
	}
	compactNext, err := runtime.Kernel.EvolutionDiff(ctx, kernel.EvolutionDiffRequest{Before: before, After: after, Scope: "knowledge", Limit: 100, Cursor: first.Cursor})
	if err != nil {
		t.Fatal(err)
	}
	legacyNext, err := runtime.Kernel.EvolutionDiff(ctx, kernel.EvolutionDiffRequest{Before: before, After: after, Scope: "knowledge", Limit: 100, Cursor: legacy})
	if err != nil {
		t.Fatal(err)
	}
	assertEvolutionJSONEqual(t, compactNext, legacyNext)
	if len(compactNext.Items) != 23 || compactNext.Cursor != "" {
		t.Fatalf("next Diff items=%d cursor=%q", len(compactNext.Items), compactNext.Cursor)
	}
	history, err := runtime.Kernel.EvolutionHistory(ctx, kernel.EvolutionHistoryRequest{Root: after, Scope: "knowledge", Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(history.Items) != 1 || history.Items[0].Change == nil || history.Cursor == "" {
		t.Fatalf("history=%#v", history)
	}
	legacyHistory := legacyEvolutionFrontier(t, history.Cursor, *history.Items[0].Change)
	historyNext, err := runtime.Kernel.EvolutionHistory(ctx, kernel.EvolutionHistoryRequest{Root: after, Scope: "knowledge", Limit: 100, Cursor: history.Cursor})
	if err != nil {
		t.Fatal(err)
	}
	oldHistoryNext, err := runtime.Kernel.EvolutionHistory(ctx, kernel.EvolutionHistoryRequest{Root: after, Scope: "knowledge", Limit: 100, Cursor: legacyHistory})
	if err != nil {
		t.Fatal(err)
	}
	assertEvolutionJSONEqual(t, historyNext, oldHistoryNext)
	ontology, err := runtime.Kernel.EvolutionDiff(ctx, kernel.EvolutionDiffRequest{Before: before, After: after, Scope: "ontology", Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if ontology.Items == nil || len(ontology.Items) != 0 || ontology.Cursor != "" {
		t.Fatalf("empty Ontology Diff=%#v", ontology)
	}
	empty, err := runtime.Kernel.EvolutionDiff(ctx, kernel.EvolutionDiffRequest{Before: after, After: after, Scope: "all"})
	if err != nil {
		t.Fatal(err)
	}
	if empty.Items == nil || len(empty.Items) != 0 {
		t.Fatalf("same State Diff=%#v", empty)
	}
}

func legacyEvolutionFrontier(t *testing.T, raw string, change kernel.Change) string {
	t.Helper()
	body, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		t.Fatal(err)
	}
	var cursor map[string]any
	if err := json.Unmarshal(body, &cursor); err != nil {
		t.Fatal(err)
	}
	if cursor["v"] != float64(2) {
		t.Fatalf("new cursor version=%#v", cursor["v"])
	}
	ref := change.BeforeRef
	if ref == "" {
		ref = change.AfterRef
	}
	public, err := json.Marshal(change)
	if err != nil {
		t.Fatal(err)
	}
	cursor["v"] = 1
	cursor["lastKey"] = fmt.Sprintf("%s\x00%s\x00%s\x00%s\x00%s", change.Kind, ref, change.Path, change.Change, public)
	body, err = json.Marshal(cursor)
	if err != nil {
		t.Fatal(err)
	}
	return base64.RawURLEncoding.EncodeToString(body)
}

func assertEvolutionJSONEqual(t *testing.T, left, right any) {
	t.Helper()
	leftBody, err := json.Marshal(left)
	if err != nil {
		t.Fatal(err)
	}
	rightBody, err := json.Marshal(right)
	if err != nil {
		t.Fatal(err)
	}
	if string(leftBody) != string(rightBody) {
		t.Fatalf("cursor continuations differ:\n%s\n%s", leftBody, rightBody)
	}
}
