//go:build lithograph_smoke

package mcpserver

import (
	"context"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bYiyLi/kg-os/internal/kernel"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestDocumentedGraphAndSearchUseSelectedBranch(t *testing.T) {
	runtime := phase16Runtime(t)
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			Input json.RawMessage `json:"input"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		var texts []string
		var text string
		if json.Unmarshal(payload.Input, &text) == nil {
			texts = []string{text}
		} else if err := json.Unmarshal(payload.Input, &texts); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		data := make([]map[string]any, len(texts))
		for index := range texts {
			data[index] = map[string]any{"object": "embedding", "index": index, "embedding": []float64{1, 0, 0}}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"object": "list", "model": "branch-fixture", "data": data})
	}))
	defer provider.Close()
	execute := func(branch, cypher string, params any) string {
		t.Helper()
		raw, err := json.Marshal(params)
		if err != nil {
			t.Fatal(err)
		}
		result, err := runtime.Kernel.ExecuteGraph(ctx, kernel.GraphExecuteRequest{Branch: branch, Cypher: cypher, Params: raw})
		if err != nil {
			t.Fatal(err)
		}
		return result.State
	}
	options := map[string]any{
		"provider": "openai-compatible", "dimensions": 3, "similarity": "cosine",
		"providerConfig": map[string]any{
			"base_url": provider.URL + "/v1", "model": "branch-fixture", "send_dimensions": false, "encoding_format": "float",
			"cache": map[string]any{"enabled": true, "path": filepath.Join(t.TempDir(), "cache.db"), "max_bytes": 16 << 20},
		},
	}
	if _, err := runtime.Kernel.EvolutionBranchCreate(ctx, kernel.BranchCreateRequest{Name: "demo", From: "branch/main"}); err != nil {
		t.Fatal(err)
	}
	for _, branch := range []string{"main", "demo"} {
		execute(branch, "CALL db.index.semantic.createNodeIndex($name, ['Doc'], 'title', $options)", map[string]any{
			"name": "document_semantic", "options": options,
		})
	}
	mainState := execute("main", "CREATE (:Doc {title:'Default branch document'})", map[string]any{})
	demoState := execute("demo", "CREATE (:Doc {title:'Selected branch document'})", map[string]any{})
	svc, err := New(runtime.Kernel, Options{Token: "graph-example-test"})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(svc.Handler())
	defer server.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "graph-example", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint: server.URL + "/mcp", DisableStandaloneSSE: true,
		HTTPClient: &http.Client{Transport: bearerRoundTripper{token: "graph-example-test", transport: http.DefaultTransport}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	search, err := fs.ReadFile(embeddedDocs, "docs/cypher/search.md")
	if err != nil {
		t.Fatal(err)
	}
	searchCode, _, _ := strings.Cut(strings.Split(string(search), "```js\n")[1], "\n```")
	for _, example := range []struct{ name, code string }{
		{"graph", documentedJavaScript(t, "graph", 0)}, {"search", searchCode},
	} {
		t.Run(example.name, func(t *testing.T) {
			reply, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "kgos_query", Arguments: map[string]any{"code": example.code}})
			if err != nil {
				t.Fatal(err)
			}
			result := mcpText(t, reply)
			if result["state"] != demoState || result["state"] == mainState {
				t.Fatalf("example read wrong Branch: %#v", result)
			}
			if example.name == "search" {
				rows := array(t, result, "rows")
				if len(rows) != 1 || rows[0].([]any)[0] != "Selected branch document" {
					t.Fatalf("search read wrong Knowledge: %#v", rows)
				}
			}
		})
	}
}
