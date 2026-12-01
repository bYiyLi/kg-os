// @vitest-environment jsdom

import { act } from "react";
import { createRoot } from "react-dom/client";
import type { ResolvedState } from "@kgos/sdk";
import type { Root } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";

import { emptyGraph, mergeGraph } from "./graph-data.js";
import type { GraphData } from "./graph-data.js";
import type { GraphReader, KnowledgeSearchResult } from "./graph-search.js";
import { connectKnowledge, searchKnowledge } from "./graph-search.js";
import { useGraphExplorer } from "./use-graph-explorer.js";

vi.mock("./graph-search.js", () => ({
  searchKnowledge: vi.fn(),
  expandKnowledge: vi.fn(),
  connectKnowledge: vi.fn()
}));

const state: ResolvedState = `commit/${"a".repeat(64)}`;
const reader: GraphReader = { query: vi.fn() };
let root: Root;
let explorer: ReturnType<typeof useGraphExplorer>;

function graph(id: string, name = id): GraphData {
  return {
    nodes: [{ id, labels: ["Example"], properties: { name } }],
    relationships: [],
    limited: false
  };
}

function linked(start: string, end: string, id = "r:1"): GraphData {
  const data = mergeGraph(graph(start), graph(end));
  data.relationships = [{ id, start, end, type: "LINK", properties: {} }];
  return data;
}

function result(data: GraphData): KnowledgeSearchResult {
  return {
    data,
    routes: [{ kind: "keyword", status: "ok", count: data.nodes.length, limited: false }]
  };
}

function pending<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason: Error) => void;
  const promise = new Promise<T>((done, fail) => {
    resolve = done;
    reject = fail;
  });
  return { promise, resolve, reject };
}

function Probe() {
  explorer = useGraphExplorer(reader, state);
  return null;
}

async function seed(data = graph("n:1")) {
  vi.mocked(searchKnowledge).mockResolvedValue(result(data));
  await act(async () => {
    await explorer.search("example");
  });
}

beforeEach(() => {
  Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
  vi.resetAllMocks();
  vi.mocked(connectKnowledge).mockResolvedValue(emptyGraph());
  const host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
  act(() => {
    root.render(<Probe />);
  });
});

afterEach(() => {
  act(() => {
    root.unmount();
  });
  document.body.replaceChildren();
});

function scopedAbortSignal(
  scope: AbortSignal | { signal: AbortSignal; domain: string } | undefined
) {
  if (scope === undefined) return undefined;
  return "signal" in scope ? scope.signal : scope;
}

it("preserves visible recent nodes after a manual link retry fails", async () => {
  await seed(mergeGraph(graph("n:1"), graph("n:2")));
  vi.mocked(connectKnowledge).mockRejectedValueOnce(new Error("Temporary graph failure"));
  await act(async () => {
    await explorer.retryLinks();
  });
  expect(explorer.data.nodes.map((node) => node.id)).toEqual(["n:1", "n:2"]);
  expect(explorer.linksFailed).toBe(true);
  expect(explorer.busy).toBe(false);
  expect(searchKnowledge).toHaveBeenCalledOnce();
});

it.each([false, true])(
  "ignores a stale manual link retry after a replacement search (failure: %s)",
  async (failed) => {
    await seed(mergeGraph(graph("n:1"), graph("n:2")));
    const request = pending<GraphData>();
    vi.mocked(connectKnowledge).mockReturnValueOnce(request.promise);
    act(() => {
      void explorer.retryLinks();
    });
    expect(explorer.busy).toBe(true);
    await act(async () => {
      await explorer.retryLinks();
    });
    expect(connectKnowledge).toHaveBeenCalledOnce();
    const scope = vi.mocked(connectKnowledge).mock.calls[0]?.[3];
    await seed(graph("n:3"));
    expect(scopedAbortSignal(scope)?.aborted).toBe(true);
    await act(async () => {
      if (failed) request.reject(new Error("Late transport failure"));
      else request.resolve(linked("n:1", "n:2"));
      await request.promise.catch(() => undefined);
    });
    expect(explorer.data.nodes.map((node) => node.id)).toEqual(["n:3"]);
    expect(explorer.data.relationships).toHaveLength(0);
    expect(explorer.linksFailed).toBe(false);
    expect(explorer.busy).toBe(false);
  }
);

it("does not query connections for an empty seed or while the reader is disconnected", async () => {
  await seed(emptyGraph());
  await act(async () => {
    await explorer.retryLinks();
  });
  expect(connectKnowledge).not.toHaveBeenCalled();
  expect(explorer.busy).toBe(false);
  function DisconnectedProbe() {
    explorer = useGraphExplorer(null, null);
    return null;
  }
  act(() => {
    root.render(<DisconnectedProbe />);
  });
  await act(async () => {
    await explorer.search("example");
    await explorer.retryLinks();
  });
  expect(searchKnowledge).toHaveBeenCalledOnce();
  expect(connectKnowledge).not.toHaveBeenCalled();
  expect(explorer.busy).toBe(false);
});

it("keeps the selected Domain when manually retrying graph connections", async () => {
  function DomainProbe() {
    explorer = useGraphExplorer(reader, state, "domain:DevelopmentDelivery");
    return null;
  }
  act(() => {
    root.render(<DomainProbe />);
  });
  await seed(mergeGraph(graph("n:1"), graph("n:2")));
  vi.mocked(connectKnowledge).mockResolvedValueOnce(linked("n:1", "n:2"));
  await act(async () => {
    await explorer.retryLinks();
  });
  const call = vi.mocked(connectKnowledge).mock.calls[0];
  expect(call?.slice(0, 3)).toEqual([reader, state, ["n:1", "n:2"]]);
  expect(call?.[3]).toMatchObject({ domain: "domain:DevelopmentDelivery" });
  expect(scopedAbortSignal(call?.[3])).toBeInstanceOf(AbortSignal);
  expect(explorer.data.relationships.map((edge) => edge.id)).toEqual(["r:1"]);
});
