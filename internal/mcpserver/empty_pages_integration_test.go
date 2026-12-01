//go:build lithograph_smoke

package mcpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Exercise the SDK visible to real MCP scripts. A JSON null must fail inside
// JavaScript before a caller can mistake it for a valid empty collection.
func TestMCPEmptyPagesAreArraysAndPaginationCompletes(t *testing.T) {
	runtime := phase16Runtime(t)
	svc, err := New(runtime.Kernel, Options{Token: "empty-pages-test"})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(svc.Handler())
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	client := mcp.NewClient(&mcp.Implementation{Name: "empty-pages", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint: server.URL + "/mcp", DisableStandaloneSSE: true,
		HTTPClient: &http.Client{Transport: bearerRoundTripper{token: "empty-pages-test", transport: http.DefaultTransport}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	call := func(tool, code string) map[string]any {
		t.Helper()
		reply, err := session.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: map[string]any{"code": code}})
		if err != nil {
			t.Fatal(err)
		}
		return mcpText(t, reply)
	}
	initial := call("kgos_query", `
const {state} = await evolution.get({state:"branch/main"});
const overview = await ontology.read({at:state});
const diff = await evolution.diff({before:state,after:state,scope:"all"});
for (const items of [overview.results[0].items,diff.items]) {
  if (!Array.isArray(items) || items.length !== 0) throw new Error("empty page must be []");
}
return {state};`)
	patch := addMatrixPatch("new:domain:EmptyPage", "name: EmptyPage\nincludes: []\n") +
		addMatrixPatch("new:node-definition:PageA", "name: PageA\nproperties:\n  - name: key\n    type: STRING\nconstraints: []\n") +
		addMatrixPatch("new:node-definition:PageB", "name: PageB\nproperties:\n  - name: key\n    type: STRING\nconstraints: []\n") +
		addMatrixPatch("new:domain:FilledPage", "name: FilledPage\nincludes:\n  - new:node-definition:PageA\n  - new:node-definition:PageB\n")
	request, err := json.Marshal(map[string]any{"branch": "main", "baseState": initial["state"], "patch": patch})
	if err != nil {
		t.Fatal(err)
	}
	created := call("kgos_mutate", "return await object.patch("+string(request)+");")
	inputs, err := json.Marshal(map[string]any{"before": initial["state"], "after": created["state"]})
	if err != nil {
		t.Fatal(err)
	}
	result := call("kgos_query", "const input="+string(inputs)+`;
const domain = await ontology.read({at:input.after,refs:["domain:EmptyPage"]});
const emptyDiff = await evolution.diff({before:input.after,after:input.after,scope:"all"});
for (const items of [domain.results[0].items,emptyDiff.items]) {
  if (!Array.isArray(items) || items.length !== 0) throw new Error("empty page must be []");
}
async function collect(read,expected) {
  let cursor;
  const seen = new Set();
  let pages = 0;
  do {
    const page = await read(cursor);
    if (!Array.isArray(page.items) || page.items.length !== 1) throw new Error("nonempty page must be an array");
    const key = JSON.stringify(page.items[0]);
    if (seen.has(key)) throw new Error("pagination repeated an item");
    seen.add(key);
    cursor = page.cursor;
    pages++;
    if (pages > expected) throw new Error("pagination did not terminate");
  } while (cursor);
  if (seen.size !== expected) throw new Error("pagination lost an item");
  return pages;
}
const overviewPages = await collect(async cursor => (await ontology.read({at:input.after,limit:1,cursor})).results[0],2);
const domainPages = await collect(async cursor => (await ontology.read({at:input.after,refs:["domain:FilledPage"],limit:1,cursor})).results[0],2);
const diffPages = await collect(cursor => evolution.diff({before:input.before,after:input.after,scope:"all",limit:1,cursor}),4);
return {overviewPages,domainPages,diffPages};`)
	if result["overviewPages"] != float64(2) || result["domainPages"] != float64(2) || result["diffPages"] != float64(4) {
		t.Fatalf("unexpected page counts: %#v", result)
	}
}
