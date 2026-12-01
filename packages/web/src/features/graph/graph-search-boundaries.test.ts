// cspell:words unconfigured

import { expect, it, vi } from "vitest";
import type {
  GraphQueryRequest,
  GraphQueryResult,
  JsonObject,
  JsonValue,
  ResolvedState
} from "@kgos/sdk";

import { searchKnowledge } from "./graph-search.js";
import type { GraphReader } from "./graph-search.js";
import {
  connectQuery,
  fulltextBatchQuery,
  fulltextQuery,
  indexQuery,
  keywordQuery,
  recentQuery,
  relatedQuery,
  semanticBatchQuery,
  semanticQuery
} from "./graph-queries.js";

const state = ("commit/" + "a".repeat(64)) as ResolvedState;
const signal = () => new AbortController().signal;

function node(id: number, name = "Node " + String(id)): JsonObject {
  return { $type: "Node", elementId: "n:" + String(id), labels: ["Thing"], properties: { name } };
}

function edge(id: number, start = 1, end = 2): JsonObject {
  return {
    $type: "Relationship",
    elementId: "r:" + String(id),
    type: "LINK",
    start: "n:" + String(start),
    end: "n:" + String(end),
    properties: {}
  };
}

function reply(
  request: GraphQueryRequest,
  columns: string[],
  rows: JsonValue[][]
): GraphQueryResult {
  return { state: request.at as ResolvedState, columns, rows };
}

interface Fixture {
  recent?: JsonValue[][];
  keyword?: JsonValue[][];
  fulltext?: JsonValue[][];
  semantic?: JsonValue[][];
  catalogs?: { fulltext?: string[]; semantic?: string[] };
  related?: JsonValue[][][];
  connections?: JsonValue[][];
  fail?: string[];
}

function fixture(options: Fixture = {}): GraphReader {
  let hop = 0;
  return {
    query: vi.fn<GraphReader["query"]>().mockImplementation(async (request) => {
      await Promise.resolve();
      if (options.fail?.includes(request.cypher) === true) throw new Error("Unavailable");
      if (request.cypher === recentQuery) return reply(request, ["n"], options.recent ?? []);
      if (request.cypher === keywordQuery) return reply(request, ["n"], options.keyword ?? []);
      if (request.cypher === relatedQuery)
        return reply(request, ["n", "r", "m", "priority"], options.related?.[hop++] ?? []);
      if (request.cypher === connectQuery)
        return reply(request, ["a", "r", "b"], options.connections ?? []);
      if (request.cypher === indexQuery) {
        const type = request.params?.["type"];
        const names = type === "FULLTEXT" ? options.catalogs?.fulltext : options.catalogs?.semantic;
        return reply(
          request,
          ["name", "type", "labelsOrTypes"],
          (names ?? []).map((name) => [name, type ?? "", ["Thing"]])
        );
      }
      if (request.cypher === fulltextQuery)
        return reply(request, ["node", "score"], options.fulltext ?? []);
      if (request.cypher === semanticQuery)
        return reply(request, ["node", "score"], options.semantic ?? []);
      if (request.cypher === fulltextBatchQuery || request.cypher === semanticBatchQuery) {
        const source = request.cypher === fulltextBatchQuery ? options.fulltext : options.semantic;
        const names = request.params?.["indexes"];
        if (!Array.isArray(names)) throw new Error("Missing index names");
        return reply(
          request,
          ["indexName", "node", "score"],
          names.flatMap((name) => (source ?? []).map((row) => [name, ...row]))
        );
      }
      throw new Error("Unexpected graph request");
    })
  };
}

function search(reader: GraphReader, at: ResolvedState, query: string, requestSignal: AbortSignal) {
  return searchKnowledge(reader, at, query, { signal: requestSignal });
}

it("rejects a non-Node keyword hit and still retains valid indexed results", async () => {
  const reader = fixture({
    keyword: [[edge(1)]],
    catalogs: { fulltext: ["text"] },
    fulltext: [[node(2), 1]]
  });
  const result = await search(reader, state, "needle", signal());
  expect(result.data.nodes.map((item) => item.id)).toEqual(["n:2"]);
  expect(result.routes[0]).toMatchObject({ status: "error", limited: true, count: 0 });
  expect(result.routes[1]).toMatchObject({ status: "ok", count: 1 });
});

it.each([
  { names: [""], description: "empty index name" },
  { names: ["same", "same"], description: "duplicate index name" }
])("rejects an invalid index catalog: $description", async ({ names }) => {
  const reader = fixture({ keyword: [[node(1)]], catalogs: { fulltext: names } });
  const result = await search(reader, state, "needle", signal());
  expect(result.data.nodes.map((item) => item.id)).toEqual(["n:1"]);
  expect(result.routes[1]).toMatchObject({ status: "error", limited: true, count: 0 });
  expect(vi.mocked(reader.query).mock.calls.some(([r]) => r.cypher === fulltextBatchQuery)).toBe(
    false
  );
});

it.each([
  { name: "not-requested", count: 1, description: "foreign index" },
  { name: "text", count: 52, description: "per-index row limit" }
])("rejects an invalid batched index result: $description", async ({ name, count }) => {
  const reader = fixture({
    keyword: [[node(1)]],
    catalogs: { fulltext: ["text", "other"] }
  });
  const original = reader.query;
  reader.query = vi.fn<GraphReader["query"]>().mockImplementation((request, options) => {
    if (request.cypher === fulltextBatchQuery)
      return Promise.resolve(
        reply(
          request,
          ["indexName", "node", "score"],
          Array.from({ length: count }, (_, i) => [name, node(i + 2), 1])
        )
      );
    return original(request, options);
  });
  const result = await search(reader, state, "needle", signal());
  expect(result.data.nodes.map((item) => item.id)).toEqual(["n:1"]);
  expect(result.routes[1]).toMatchObject({ status: "error", limited: true, count: 0 });
  expect(vi.mocked(reader.query).mock.calls.some(([r]) => r.cypher === fulltextQuery)).toBe(false);
});

it("preserves Domain on each single-index fallback after a failed batch", async () => {
  const reader = fixture({
    catalogs: { fulltext: ["text"] },
    fulltext: [[node(1), 1]],
    fail: [fulltextBatchQuery]
  });
  const result = await searchKnowledge(reader, state, "needle", {
    signal: signal(),
    domain: "domain:DevelopmentDelivery"
  });
  expect(result.data.nodes.map((item) => item.id)).toEqual(["n:1"]);
  const fallback = vi
    .mocked(reader.query)
    .mock.calls.find(([request]) => request.cypher === fulltextQuery);
  expect(fallback?.[0]).toMatchObject({ at: state, domain: "domain:DevelopmentDelivery" });
  expect(result.routes[1]).toMatchObject({ status: "ok", count: 1 });
});
