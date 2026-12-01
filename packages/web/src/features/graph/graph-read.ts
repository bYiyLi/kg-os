import type { GraphQueryRequest, GraphQueryResult, JsonValue, RequestOptions } from "@kgos/sdk";

export interface GraphReader {
  query: (request: GraphQueryRequest, options?: RequestOptions) => Promise<GraphQueryResult>;
}

interface CheckedRequest {
  request: GraphQueryRequest;
  columns: string[];
  rows: number;
}

export type RunQuery = (input: CheckedRequest) => Promise<JsonValue[][]>;

function invalidResponse(): never {
  throw new Error("Invalid knowledge search response");
}

function checkedRows(result: GraphQueryResult, input: CheckedRequest): JsonValue[][] {
  if (
    result.state !== input.request.at ||
    !Array.isArray(result.columns) ||
    result.columns.length !== input.columns.length ||
    !result.columns.every((value, index) => value === input.columns[index]) ||
    !Array.isArray(result.rows) ||
    result.rows.length > input.rows ||
    !result.rows.every((row) => Array.isArray(row) && row.length === input.columns.length)
  )
    invalidResponse();
  return result.rows;
}

export async function timedQuery(
  reader: GraphReader,
  input: CheckedRequest,
  signal: AbortSignal
): Promise<JsonValue[][]> {
  signal.throwIfAborted();
  const controller = new AbortController();
  const abort = () => {
    controller.abort(signal.reason);
  };
  signal.addEventListener("abort", abort, { once: true });
  const timeout = setTimeout(() => {
    controller.abort(new DOMException("Knowledge read timed out", "TimeoutError"));
  }, 15_000);
  try {
    const response = await cancelableQuery(reader, input.request, controller.signal);
    controller.signal.throwIfAborted();
    return checkedRows(response, input);
  } finally {
    clearTimeout(timeout);
    signal.removeEventListener("abort", abort);
  }
}

async function cancelableQuery(
  reader: GraphReader,
  request: GraphQueryRequest,
  signal: AbortSignal
): Promise<GraphQueryResult> {
  let cleanup: (() => void) | undefined;
  const aborted = new Promise<never>((_resolve, reject) => {
    const stop = () => {
      const reason: unknown = signal.reason;
      reject(
        reason instanceof Error
          ? reason
          : new DOMException("Knowledge read cancelled", "AbortError")
      );
    };
    signal.addEventListener("abort", stop, { once: true });
    cleanup = () => {
      signal.removeEventListener("abort", stop);
    };
  });
  try {
    signal.throwIfAborted();
    return await Promise.race([reader.query(request, { signal }), aborted]);
  } finally {
    cleanup?.();
  }
}

export function queryRunner(reader: GraphReader, signal: AbortSignal): RunQuery {
  let active = 0;
  let bytes = 0;
  let exhausted = false;
  const queue: (() => void)[] = [];
  async function acquire() {
    if (active < 4) {
      active++;
      return;
    }
    await new Promise<void>((resolve) => queue.push(resolve));
  }
  function release() {
    const next = queue.shift();
    if (next === undefined) active--;
    else next();
  }
  return async (input) => {
    await acquire();
    try {
      signal.throwIfAborted();
      if (exhausted) throw new Error("Knowledge search response budget exceeded");
      const rows = await timedQuery(reader, input, signal);
      bytes += new TextEncoder().encode(JSON.stringify(rows)).byteLength;
      if (bytes > 32 * 1024 * 1024) {
        exhausted = true;
        throw new Error("Knowledge search response budget exceeded");
      }
      return rows;
    } finally {
      release();
    }
  };
}
