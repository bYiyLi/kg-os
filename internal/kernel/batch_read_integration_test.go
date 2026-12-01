//go:build lithograph_smoke

package kernel_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bYiyLi/kg-os/internal/kernel"
	"github.com/bYiyLi/kg-os/internal/lithograph"
	"github.com/bYiyLi/kg-os/internal/observability"
)

func TestKnowledgeBatchReadUsesIdentitySeeks(t *testing.T) {
	root := t.TempDir()
	writeKernelIntegrationConfig(t, root)
	ctx := context.Background()
	runtime, err := openKernelIntegrationRuntime(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer runtime.Close()
	_, err = runtime.Database.Execute(ctx, lithograph.ExecuteRequest{Branch: "main", Cypher: "UNWIND range(1, 100) AS i CREATE (n:Batch {value:i}) CREATE (n)-[:SELF]->(n)"})
	if err != nil {
		t.Fatal(err)
	}
	state, err := runtime.Database.ResolveState(ctx, "branch/main")
	if err != nil {
		t.Fatal(err)
	}
	query, err := runtime.Database.Query(ctx, lithograph.QueryRequest{At: state, Cypher: "MATCH (n:Batch)-[r:SELF]->() RETURN elementId(n) AS n, elementId(r) AS r ORDER BY n"})
	if err != nil {
		t.Fatal(err)
	}
	nodes, rels := []string{}, []string{}
	for _, row := range query.Result.Rows {
		var n, r string
		if err := json.Unmarshal(row[0], &n); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(row[1], &r); err != nil {
			t.Fatal(err)
		}
		nodes = append(nodes, n)
		rels = append(rels, r)
	}
	if len(nodes) != 100 {
		t.Fatalf("seed nodes=%d", len(nodes))
	}
	observer, err := observability.New(io.Discard, "INFO")
	if err != nil {
		t.Fatal(err)
	}
	storePath := filepath.Join(root, "batch-traces")
	store, err := observability.OpenStore(storePath, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	observer.AttachStore(store)
	ids := []string{}
	for _, count := range []int{1, 4, 24, 100} {
		refs := nodes[:count]
		handler := observability.HTTPMiddleware(observer, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			result, err := runtime.Kernel.ReadObjects(r.Context(), kernel.ObjectReadRequest{At: state, Refs: refs})
			if err != nil {
				t.Error(err)
				w.WriteHeader(500)
				return
			}
			if len(result.Results) != count {
				t.Errorf("count=%d", len(result.Results))
			}
			for i, item := range result.Results {
				if item.Ref != refs[i] {
					t.Errorf("order=%s want=%s", item.Ref, refs[i])
				}
			}
		}))
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest("POST", "/api/v1/object/read", nil))
		if response.Code != 200 {
			t.Fatalf("status=%d", response.Code)
		}
		ids = append(ids, response.Header().Get(observability.RequestIDHeader))
	}
	mixed := []string{rels[2], nodes[1], rels[0], nodes[0]}
	text, err := runtime.Kernel.ReadObjectTexts(ctx, kernel.ObjectReadRequest{At: state, Refs: mixed})
	if err != nil {
		t.Fatal(err)
	}
	for i, item := range text.Results {
		if item.Ref != mixed[i] || item.Body == "" {
			t.Fatalf("mixed text=%#v", text)
		}
	}
	for _, refs := range [][]string{{nodes[0], nodes[0]}, {nodes[0], "n:18446744073709551615"}} {
		result, err := runtime.Kernel.ReadObjects(ctx, kernel.ObjectReadRequest{At: state, Refs: refs})
		if err == nil || len(result.Results) != 0 {
			t.Fatalf("invalid batch result=%#v err=%v", result, err)
		}
	}
	for _, count := range []int{4, 24} {
		_, err := runtime.Database.Execute(ctx, lithograph.ExecuteRequest{Branch: "main", Cypher: "MATCH (n:Batch) WHERE n.value <= $count SET n.changed = true", Params: map[string]any{"count": count}})
		if err != nil {
			t.Fatal(err)
		}
		after, err := runtime.Database.ResolveState(ctx, "branch/main")
		if err != nil {
			t.Fatal(err)
		}
		handler := observability.HTTPMiddleware(observer, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			result, err := runtime.Kernel.EvolutionDiff(r.Context(), kernel.EvolutionDiffRequest{Before: state, After: after, Scope: "ontology", Limit: 1})
			if err != nil {
				t.Error(err)
				w.WriteHeader(500)
				return
			}
			if result.Items == nil || len(result.Items) != 0 {
				t.Errorf("ontology diff=%#v", result)
			}
		}))
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest("POST", "/api/v1/evolution/diff", nil))
		if response.Code != 200 {
			t.Fatal(response.Code)
		}
		ids = append(ids, response.Header().Get(observability.RequestIDHeader))
	}
	if err := observer.Close(ctx); err != nil {
		t.Fatal(err)
	}
	reopened, err := observability.OpenStore(storePath, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close(ctx)
	previousDiffCount := 0
	for i, id := range ids {
		trace, err := reopened.Get(ctx, observability.RequestGetInput{RequestID: id})
		if err != nil {
			t.Fatal(err)
		}
		count := 0
		for _, span := range trace.Spans {
			if span.Name == "lithograph.execute" {
				count++
			}
		}
		if i < 4 {
			t.Logf("batch %d: %d executions", []int{1, 4, 24, 100}[i], count)
			if count != 3 {
				t.Errorf("batch %d executions=%d want3", i, count)
			}
		} else {
			t.Logf("ontology diff %d changed Knowledge nodes: %d executions", []int{4, 24}[i-4], count)
			if count > 30 || (previousDiffCount != 0 && count != previousDiffCount) {
				t.Errorf("ontology diff cost grew: previous=%d current=%d", previousDiffCount, count)
			}
			previousDiffCount = count
		}
	}
	for _, kind := range []string{"Node", "Relationship"} {
		matches, columns := []string{}, []string{}
		params := map[string]any{}
		for i := 0; i < 24; i++ {
			suffix := fmt.Sprint(i)
			params["ref"+suffix] = nodes[i]
			matches = append(matches, "OPTIONAL MATCH (n"+suffix+") WHERE elementId(n"+suffix+")=$ref"+suffix)
			columns = append(columns, "n"+suffix)
			if kind == "Relationship" {
				params["ref"+suffix] = rels[i]
				matches[i] = "OPTIONAL MATCH (a" + suffix + ")-[r" + suffix + "]->(b" + suffix + ") WHERE elementId(r" + suffix + ")=$ref" + suffix
				columns[i] = "r" + suffix
			}
		}
		profile, err := runtime.Database.Query(ctx, lithograph.QueryRequest{At: state, Cypher: "PROFILE " + strings.Join(matches, " ") + " RETURN " + strings.Join(columns, ","), Params: params})
		if err != nil {
			t.Fatal(err)
		}
		var summary struct {
			Metrics struct {
				DBHits int `json:"dbHits"`
			} `json:"metrics"`
		}
		if err := json.Unmarshal(profile.Result.Summary, &summary); err != nil {
			t.Fatal(err)
		}
		t.Logf("24 %s identity lookup dbHits=%d", kind, summary.Metrics.DBHits)
		expected := 48
		if kind == "Relationship" {
			expected = 72
		}
		if summary.Metrics.DBHits != expected || strings.Contains(string(profile.Result.Summary), "NodeScan") {
			t.Errorf("unexpected plan %s", profile.Result.Summary)
		}
	}

}

func TestEmptyOntologyPagesEncodeAsArrays(t *testing.T) {
	root := t.TempDir()
	writeKernelIntegrationConfig(t, root)
	ctx := context.Background()
	runtime, err := openKernelIntegrationRuntime(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer runtime.Close()
	result, err := runtime.Kernel.ReadOntology(ctx, kernel.OntologyReadRequest{At: "branch/main"})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"items":[]`) {
		t.Fatal(fmt.Sprint(string(raw)))
	}
}

func TestKeywordScanProfileWithDomainGraphView(t *testing.T) {
	root := t.TempDir()
	writeKernelIntegrationConfig(t, root)
	ctx := context.Background()
	runtime, err := openKernelIntegrationRuntime(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	defer runtime.Close()
	keyword := "PROFILE MATCH (n) WHERE NOT n:__kgos_internal AND any(key IN keys(n) WHERE CASE WHEN n[key] IS :: STRING THEN toLower(n[key]) CONTAINS toLower($query) ELSE false END) RETURN n ORDER BY elementId(n) LIMIT 51"
	previousHits := 0
	for _, size := range []int{50, 500} {
		_, err := runtime.Database.Execute(ctx, lithograph.ExecuteRequest{Branch: "main", Cypher: "UNWIND range($start, $end) AS i CREATE (n:SearchFixture {body:'common'}) SET n:$(CASE WHEN i % 10=0 THEN 'Small' ELSE 'SearchFixture' END)", Params: map[string]any{"start": previousHits / 2, "end": size - 1}})
		if err != nil {
			t.Fatal(err)
		}
		state, err := runtime.Database.ResolveState(ctx, "branch/main")
		if err != nil {
			t.Fatal(err)
		}
		for _, scope := range []string{"global", "domain"} {
			for _, term := range []string{"common", "no-match-41"} {
				var view json.RawMessage
				if scope == "domain" {
					view = json.RawMessage(`{"requireAnyLabels":["Small"],"excludeAnyLabels":["__kgos_internal"]}`)
				}
				result, err := runtime.Database.Query(ctx, lithograph.QueryRequest{At: state, Cypher: keyword, Params: map[string]any{"query": term}, GraphView: view})
				if err != nil {
					t.Fatal(err)
				}
				var summary struct {
					Metrics struct {
						DBHits int `json:"dbHits"`
					} `json:"metrics"`
				}
				if err := json.Unmarshal(result.Result.Summary, &summary); err != nil {
					t.Fatal(err)
				}
				t.Logf("nodes=%d scope=%s term=%s rows=%d dbHits=%d", size, scope, term, len(result.Result.Rows), summary.Metrics.DBHits)
				if term == "no-match-41" && len(result.Result.Rows) != 0 {
					t.Fatal("unexpected keyword match")
				}
				if scope == "global" && term == "no-match-41" {
					if summary.Metrics.DBHits != size*2 {
						t.Fatalf("scan=%d expected=%d", summary.Metrics.DBHits, size*2)
					}
					previousHits = summary.Metrics.DBHits
				}
			}
		}
	}
}
