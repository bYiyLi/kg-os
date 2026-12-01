import type { GraphQueryRequest, GraphQueryResult, ResolvedState } from "@kgos/sdk";
import { expect, it, vi } from "vitest";

import { queryRunner, timedQuery } from "./graph-read.js";
import type { GraphReader } from "./graph-read.js";

const state: ResolvedState = `commit/${"a".repeat(64)}`;
const request: GraphQueryRequest = { at: state, cypher: "RETURN 1 AS n" };
const input = { request, columns: ["n"], rows: 1 };
const response: GraphQueryResult = { state, columns: ["n"], rows: [[1]] };

it("queues excess concurrent graph reads and releases slots even after a transport failure", async () => {
  const replies = Array.from({ length: 6 }, () => Promise.withResolvers<GraphQueryResult>());
  let started = 0;
  const reader: GraphReader = {
    query: vi.fn(() => {
      const reply = replies[started++];
      if (reply === undefined) throw new Error("Unexpected graph read");
      return reply.promise;
    })
  };
  const run = queryRunner(reader, new AbortController().signal);
  const pending = replies.map(() => run(input));
  const results = Promise.allSettled(pending);

  await vi.waitFor(() => {
    expect(reader.query).toHaveBeenCalledTimes(4);
  });
  replies[0]?.reject(new Error("Temporary graph failure"));
  await vi.waitFor(() => {
    expect(reader.query).toHaveBeenCalledTimes(5);
  });
  replies[1]?.resolve(response);
  await vi.waitFor(() => {
    expect(reader.query).toHaveBeenCalledTimes(6);
  });
  for (const reply of replies.slice(2)) reply.resolve(response);

  expect(await results).toEqual([
    { status: "rejected", reason: new Error("Temporary graph failure") },
    ...Array.from({ length: 5 }, () => ({ status: "fulfilled", value: [[1]] }))
  ]);
});

it("cancels an active transport with a non-Error abort reason without accepting a late response", async () => {
  const transport = Promise.withResolvers<GraphQueryResult>();
  const reader: GraphReader = { query: vi.fn(() => transport.promise) };
  const controller = new AbortController();
  const pending = timedQuery(reader, input, controller.signal);
  controller.abort("search scope changed");
  await expect(pending).rejects.toMatchObject({ name: "AbortError" });
  expect(vi.mocked(reader.query).mock.calls[0]?.[1]?.signal?.aborted).toBe(true);
  transport.resolve(response);
});
