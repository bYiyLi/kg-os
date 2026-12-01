import { expect, it, vi } from "vitest";
import type {
  GraphQueryRequest,
  GraphQueryResult,
  JsonObject,
  JsonValue,
  ResolvedState
} from "@kgos/sdk";
import { connectKnowledge, searchKnowledge } from "./graph-search.js";
import type { GraphReader } from "./graph-search.js";
import {
  connectQuery,
  fulltextBatchQuery,
  semanticBatchQuery,
  indexQuery,
  keywordQuery,
  relatedQuery
} from "./graph-queries.js";

const state = ("commit/" + "a".repeat(64)) as ResolvedState;
const signal = () => new AbortController().signal;
function node(id: number): JsonObject {
  return { $type: "Node", elementId: "n:" + String(id), labels: ["Thing"], properties: {} };
}
function edge(id: number): JsonObject {
  return {
    $type: "Relationship",
    elementId: "r:" + String(id),
    type: "LINK",
    start: "n:1",
    end: "n:2",
    properties: {}
  };
}
function fixture(body: string): GraphReader {
  const first = { ...node(1), properties: { body } };
  const second = { ...node(2), properties: { body } };
  return {
    query: vi
      .fn<GraphReader["query"]>()
      .mockImplementation((request: GraphQueryRequest): Promise<GraphQueryResult> => {
        let columns: string[];
        let rows: JsonValue[][];
        switch (request.cypher) {
          case keywordQuery:
            columns = ["n"];
            rows = [[first], [second]];
            break;
          case indexQuery: {
            columns = ["name", "type", "labelsOrTypes"];
            const type = request.params?.["type"];
            rows = [[type === "FULLTEXT" ? "text" : "meaning", type as string, ["Thing"]]];
            break;
          }
          case fulltextBatchQuery:
            columns = ["indexName", "node", "score"];
            rows = [
              ["text", first, 1],
              ["text", second, 0.5]
            ];
            break;
          case semanticBatchQuery:
            columns = ["indexName", "node", "score"];
            rows = [
              ["meaning", first, 1],
              ["meaning", second, 0.5]
            ];
            break;
          case relatedQuery:
            columns = ["n", "r", "m", "priority"];
            rows = [];
            break;
          case connectQuery:
            columns = ["a", "r", "b"];
            rows = [[first, edge(1), second]];
            break;
          default:
            throw new Error("Unexpected query");
        }
        return Promise.resolve({ state, columns, rows });
      })
  };
}
function search(reader: GraphReader, at: ResolvedState, query: string, requestSignal: AbortSignal) {
  return searchKnowledge(reader, at, query, { signal: requestSignal });
}

it.each([
  { margin: -1024, failed: false },
  { margin: 1024, failed: true }
])(
  "accounts for the final connection response at the search budget boundary ($margin bytes)",
  async ({ margin, failed }) => {
    const blank = { ...node(1), properties: { body: "" } };
    const next = { ...node(2), properties: { body: "" } };
    const responses = [
      [[blank], [next]],
      [["text", "FULLTEXT", ["Thing"]]],
      [["meaning", "SEMANTIC", ["Thing"]]],
      [
        ["text", blank, 1],
        ["text", next, 0.5]
      ],
      [
        ["meaning", blank, 1],
        ["meaning", next, 0.5]
      ],
      [],
      [[blank, edge(1), next]]
    ];
    const overhead = responses.reduce((total, rows) => total + JSON.stringify(rows).length, 0);
    const body = "x".repeat(Math.floor((32 * 1024 * 1024 - overhead + margin) / 8));
    const reader = fixture(body);
    const result = await search(reader, state, "needle", signal());
    expect(result.data.nodes.map((item) => item.id)).toEqual(["n:1", "n:2"]);
    expect(result.routes.slice(0, 3).map((route) => route.status)).toEqual(["ok", "ok", "ok"]);
    expect(result.routes.at(-1)).toMatchObject({
      status: failed ? "error" : "ok",
      limited: failed
    });
    expect(result.data.relationships).toHaveLength(failed ? 0 : 1);
    expect(result.data.limited).toBe(failed);
    expect(
      vi.mocked(reader.query).mock.calls.filter(([request]) => request.cypher === connectQuery)
    ).toHaveLength(1);
    const retried = await connectKnowledge(reader, state, ["n:1", "n:2"], signal());
    expect(retried.relationships).toHaveLength(1);
  }
);
