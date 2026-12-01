// cspell:words srmo getconf NPROCESSORS ONLN VmRSS rss
import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import { mkdir, readFile, rename, writeFile } from "node:fs/promises";
import { createServer } from "node:net";
import { dirname, resolve } from "node:path";
import { performance } from "node:perf_hooks";

import { Client } from "@modelcontextprotocol/sdk/client/index.js";
import { StreamableHTTPClientTransport } from "@modelcontextprotocol/sdk/client/streamableHttp.js";

import { readMcpToolEnvelope } from "./mcp-tool-result.mjs";
import { runCapture } from "./process.mjs";

// The launcher controls both target and storage. It cannot target an existing Instance.
assert.equal(process.platform, "linux", "Capacity tests run on the Linux host");
assert.equal(process.arch, "x64");
const image = process.env.KGOS_CAPACITY_IMAGE;
assert.ok(image, "KGOS_CAPACITY_IMAGE is required");
const nodes = Number(process.env.KGOS_CAPACITY_NODES ?? 10000);
const mode = process.env.KGOS_CAPACITY_MODE ?? "dense-graph";
assert.ok(["dense-graph", "nodes-only"].includes(mode));
assert.ok([10000, 100000, 1000000].includes(nodes), "Choose a documented capacity tier");
const checks = process.env.KGOS_CAPACITY_CHECKS ?? "all";
assert.ok(["all", "storage", "writes"].includes(checks));
const fulltext = process.env.KGOS_CAPACITY_FULLTEXT ?? "on";
assert.ok(["on", "off"].includes(fulltext));
const samples = Number(process.env.KGOS_CAPACITY_SAMPLES ?? 100);
assert.ok(Number.isInteger(samples) && samples >= 10 && samples <= 1000);
const batchSize = Number(process.env.KGOS_CAPACITY_BATCH ?? 1000);
assert.ok(Number.isInteger(batchSize) && batchSize >= 100 && batchSize <= 5000);
const identity = randomUUID();
const container = "kgos-capacity-" + identity;
const volume = container + "-data";
const output = resolve(process.env.KGOS_CAPACITY_REPORT ?? ".cache/capacity/" + identity + ".json");
const branch = "capacity";
const report = {
  startedAt: new Date().toISOString(),
  image,
  resources: { container, volume },
  seed: 41,
  mode,
  checks,
  fixture: { fulltext },
  target: { nodes, relationships: mode === "dense-graph" ? nodes * 5 : 0 },
  limits: { memoryBytes: 1073741824, swapBytes: 0 },
  batchSize,
  samples,
  result: "running",
  commits: [],
  operations: {},
  checkpoints: []
};
let port;
let token;
let client;
let transport;
let hasVolume = false;
let hasContainer = false;
let stage = "initialize";
let workload = "nodes";

const docker = async (...args) => (await runCapture("docker", args)).stdout.trim();
const encode = (value) => JSON.stringify(value);
const delay = (ms) => new Promise((done) => setTimeout(done, ms));
async function save() {
  await mkdir(dirname(output), { recursive: true });
  await writeFile(output + ".tmp", encode(report) + "\n", { mode: 0o600 });
  await rename(output + ".tmp", output);
}
function distribution(values) {
  const sorted = [...values].sort((a, b) => a - b);
  const percentile = (p) => sorted[Math.max(0, Math.ceil(sorted.length * p) - 1)] ?? null;
  return {
    count: values.length,
    p50Ms: percentile(0.5),
    p95Ms: percentile(0.95),
    p99Ms: percentile(0.99),
    maxMs: sorted.at(-1) ?? null
  };
}
async function invoke(tool, code) {
  const raw = await client.callTool({ name: tool, arguments: { code } }, undefined, {
    timeout: 45000
  });
  const envelope = readMcpToolEnvelope(raw);
  if (envelope.code !== "ok")
    throw new Error(
      tool +
        " returned " +
        envelope.code +
        ": " +
        envelope.message +
        " " +
        encode(envelope.details ?? {})
    );
  return envelope.data;
}
const query = (code) => invoke("kgos_query", code);
const mutate = (code) => invoke("kgos_mutate", code);
const currentHead = async () =>
  (await query("return await evolution.get({state:'branch/capacity'});")).state;
const graph = (at, cypher, params = {}, domain) =>
  query(
    "return await graph.query(" +
      encode({ at, cypher, params, ...(domain ? { domain } : {}) }) +
      ");"
  );
async function execute(cypher, params = {}) {
  const before = await currentHead();
  const start = performance.now();
  const result = await mutate(
    "return await graph.execute(" + encode({ branch, cypher, params }) + ");"
  );
  const after = await currentHead();
  assert.notEqual(after, before, "Import must produce a new confirmed commit");
  report.commits.push({
    stage,
    before,
    after,
    ms: performance.now() - start,
    range: { offset: params.offset, end: params.end }
  });
  await save();
  return result;
}
async function disconnect() {
  await client?.close().catch(() => undefined);
  await transport?.close().catch(() => undefined);
}
async function connect() {
  transport = new StreamableHTTPClientTransport(new URL("http://127.0.0.1:" + port + "/mcp"), {
    requestInit: { headers: { Authorization: "Bearer " + token } }
  });
  client = new Client({ name: "kgos-capacity", version: "1.0.0" });
  await client.connect(transport);
}
async function ready() {
  for (let attempt = 0; attempt < 150; attempt++) {
    const response = await fetch("http://127.0.0.1:" + port + "/mcp").catch(() => undefined);
    await response?.body?.cancel();
    if (response?.status === 401) return;
    await delay(200);
  }
  throw new Error("Isolated capacity Instance did not become ready");
}
async function checkpoint() {
  const raw = await docker(
    "exec",
    container,
    "sh",
    "-ec",
    "cat /sys/fs/cgroup/memory.max /sys/fs/cgroup/memory.swap.max /sys/fs/cgroup/memory.peak /sys/fs/cgroup/memory.current; cat /sys/fs/cgroup/memory.events; cat /sys/fs/cgroup/cpu.stat; awk '/VmRSS/ { print \"rss_kib\", $2 }' /proc/1/status; find /workspace/.kgos -maxdepth 1 -type f -name 'kgos.db*' -printf '%f %s\\n'"
  );
  const [memoryMax, swapMax, memoryPeak, memoryCurrent, ...lines] = raw.split("\n");
  assert.equal(Number(memoryMax), report.limits.memoryBytes);
  assert.equal(Number(swapMax), 0);
  const metrics = Object.fromEntries(
    lines.map((line) => line.split(/\s+/)).map(([key, value]) => [key, Number(value)])
  );
  const sample = {
    stage,
    at: new Date().toISOString(),
    memoryPeak: Number(memoryPeak),
    memoryCurrent: Number(memoryCurrent),
    ...metrics
  };
  report.checkpoints.push(sample);
  assert.equal(metrics.oom_kill, 0, "Capacity workload exceeded the 1 GiB cgroup");
  await save();
}
async function initialize() {
  const server = createServer();
  await new Promise((done) => server.listen(0, "127.0.0.1", done));
  port = server.address().port;
  await new Promise((done) => server.close(done));
  report.imageIdentity = JSON.parse(
    await docker("image", "inspect", image, "--format", "{{json .Id}}")
  );
  report.manifest = JSON.parse(
    await docker(
      "run",
      "--rm",
      "--network",
      "none",
      "--entrypoint",
      "cat",
      image,
      "/opt/kgos/manifest.json"
    )
  );
  const disk = (await runCapture("df", ["-Pk", "."])).stdout
    .trim()
    .split("\n")
    .at(-1)
    .trim()
    .split(/\s+/);
  const freeDiskBytes = Number(disk[3]) * 1024;
  let requiredDiskBytes = 1024 ** 3;
  if (nodes > 10000) {
    assert.ok(
      process.env.KGOS_CAPACITY_PREVIOUS_REPORT,
      "Higher tiers require the previous measured report"
    );
    const previous = JSON.parse(await readFile(process.env.KGOS_CAPACITY_PREVIOUS_REPORT, "utf8"));
    assert.equal(
      mode === "nodes-only" ? previous.nodeVerified?.nodes : previous.verified?.nodes,
      nodes / 10,
      "Previous tier must have verified storage"
    );
    const sizes = previous.checkpoints.map((point) =>
      Object.entries(point)
        .filter(([key]) => key.startsWith("kgos.db"))
        .reduce((sum, [, value]) => sum + value, 0)
    );
    const lastSize = Math.max(...sizes);
    assert.ok(Number.isFinite(lastSize) && lastSize > 0, "Previous database size is required");
    requiredDiskBytes = Math.max(requiredDiskBytes, lastSize * 20);
  }
  report.diskPreflight = { freeDiskBytes, requiredDiskBytes };
  assert.ok(
    freeDiskBytes >= requiredDiskBytes,
    "Insufficient disk for the measured next tier plus recovery headroom"
  );
  report.host = (
    await runCapture("sh", ["-ec", "uname -srmo; getconf _NPROCESSORS_ONLN; df -k ."])
  ).stdout.trim();
  await docker("volume", "create", volume);
  hasVolume = true;
  const config =
    '[server]\npublic_origin = "https://capacity.example.invalid"\n[cache]\npath = "cache/embedding.db"\nmax_size_mb = 16\n[fulltext]\nanalyzer = "jieba"\n[embedding]\nbase_url = "https://example.invalid/v1"\nmodel = "capacity"\ndimensions = 3\nsimilarity = "cosine"\napi_key_env = ""\n';
  await docker(
    "run",
    "--rm",
    "--network",
    "none",
    "-v",
    volume + ":/workspace",
    "--entrypoint",
    "sh",
    image,
    "-ec",
    "mkdir -p /workspace/.kgos; printf '%s' '" + config + "' > /workspace/.kgos/config.toml"
  );
  await docker(
    "run",
    "--rm",
    "--network",
    "none",
    "--memory",
    "1g",
    "--memory-swap",
    "1g",
    "-v",
    volume + ":/workspace",
    image,
    "init",
    "--root",
    "/workspace"
  );
  await docker(
    "run",
    "-d",
    "--name",
    container,
    "--network",
    "host",
    "--memory",
    "1g",
    "--memory-swap",
    "1g",
    "--log-opt",
    "max-size=10m",
    "--log-opt",
    "max-file=2",
    "-v",
    volume + ":/workspace",
    image,
    "--root",
    "/workspace",
    "--host",
    "127.0.0.1",
    "--port",
    String(port)
  );
  hasContainer = true;
  token = JSON.parse(await docker("exec", container, "cat", "/workspace/.kgos/auth.json")).token;
  await ready();
  await connect();
  const start = await query("return await evolution.get({state:'branch/main'});");
  await mutate(
    "return await evolution.branch.create(" + encode({ name: branch, from: start.state }) + ");"
  );
  await checkpoint();
}
function addObject(target, body) {
  const content = body.trimEnd().split("\n");
  return [
    "diff --git a/" + target + " b/" + target,
    "new file mode 100644",
    "--- /dev/null",
    "+++ b/" + target,
    "@@ -0,0 +1," + content.length + " @@",
    ...content.map((line) => "+" + line),
    ""
  ].join("\n");
}
async function model() {
  stage = "model";
  const itemBody =
    'name: "CapacityItem"\nproperties:\n  - name: "key"\n    type: "INTEGER"\n    unique: true\n  - name: "body"\n    type: "STRING"\n    indexes:\n      - name: "capacity_text"\n        type: "fulltext"\nconstraints: []\n';
  const patch =
    addObject(
      "new:node-definition:CapacityItem",
      fulltext === "on"
        ? itemBody
        : itemBody.replace(/ {4}indexes:\n {6}- name: "capacity_text"\n {8}type: "fulltext"\n/, "")
    ) +
    addObject(
      "new:node-definition:CapacitySmall",
      'name: "CapacitySmall"\nproperties:\n  - name: "key"\n    type: "INTEGER"\nconstraints: []\n'
    ) +
    addObject(
      "new:domain:CapacitySmall",
      'name: "CapacitySmall"\nincludes:\n  - "new:node-definition:CapacitySmall"\n'
    );
  await mutate(
    "return await object.patch(" + encode({ branch, baseState: await currentHead(), patch }) + ");"
  );
}
async function importGraph() {
  stage = "nodes";
  const started = performance.now();
  const nodeRefs = new Array(nodes);
  for (let offset = 0; offset < nodes; offset += batchSize) {
    const created = await execute(
      "UNWIND range($offset, $end) AS i CREATE (n:CapacityItem {key:i,body:CASE WHEN i % 100 = 0 THEN $longBody ELSE $body END}) SET n:$(CASE WHEN i % 100 = 0 THEN 'CapacitySmall' ELSE 'CapacityItem' END) RETURN n.key,elementId(n)",
      {
        offset,
        end: Math.min(nodes, offset + batchSize) - 1,
        body: "capacity common text ".repeat(6),
        longBody: "capacity common long text ".repeat(164)
      }
    );
    for (const [key, id] of created.rows) nodeRefs[key] = id;
    if (offset % (batchSize * 10) === 0) await checkpoint();
  }
  assert.equal(nodeRefs.filter(Boolean).length, nodes);
  report.firstFixtureRef = nodeRefs[0];
  report.nodeImport = { ms: performance.now() - started, count: nodes };
  stage = "relationships";
  if (checks === "writes") await writeDiagnostics(await currentHead(), nodeRefs.slice(0, 2));
  if (checks === "all") {
    await online();
    await workflowChecks();
    await restart(false);
  }
  if (mode === "nodes-only") {
    await verifyCounts(await currentHead());
    return;
  }
  stage = "relationships";
  const relationshipBatchSize = Number(process.env.KGOS_CAPACITY_RELATIONSHIP_BATCH ?? 25);
  assert.ok(
    Number.isInteger(relationshipBatchSize) &&
      relationshipBatchSize >= 1 &&
      relationshipBatchSize <= 100
  );
  report.relationshipBatchSize = relationshipBatchSize;
  const edgesStarted = performance.now();
  for (let offset = 0; offset < nodes * 5; offset += relationshipBatchSize) {
    const parameters = { offset, end: Math.min(nodes * 5, offset + relationshipBatchSize) - 1 };
    const statements = [];
    for (let index = 0; index <= parameters.end - offset; index++) {
      const sequence = offset + index;
      parameters["a" + index] = nodeRefs[sequence % 10 === 0 ? 0 : sequence % nodes];
      parameters["b" + index] = nodeRefs[(sequence * 41 + 1) % nodes];
      parameters["s" + index] = sequence;
      statements.push(
        "CALL () { MATCH (a) WHERE elementId(a)=$a" +
          index +
          " MATCH (b) WHERE elementId(b)=$b" +
          index +
          " CREATE (a)-[:CAPACITY_LINK {sequence:$s" +
          index +
          "}]->(b) RETURN 1 AS created" +
          index +
          " }"
      );
    }
    const result = await execute(statements.join(" ") + " RETURN 1 AS created", parameters);
    assert.equal(result.rows[0][0], 1);
    if (offset % (relationshipBatchSize * 10) === 0) await checkpoint();
  }
  report.relationshipImport = { ms: performance.now() - edgesStarted, count: nodes * 5 };
  await verifyCounts(await currentHead());
  if (checks === "all") {
    report.nodeOperations = report.operations;
    report.operations = {};
    workload = "dense";
    await online();
    await workflowChecks();
    report.denseOperations = report.operations;
  }
}
async function verifyCounts(at) {
  const countNodes = Number((await graph(at, "MATCH (n:CapacityItem) RETURN count(n)")).rows[0][0]);
  const countEdges = Number(
    (await graph(at, "MATCH ()-[r:CAPACITY_LINK]->() RETURN count(r)")).rows[0][0]
  );
  assert.equal(countNodes, nodes);
  assert.equal(countEdges, report.target.relationships);
  const invalid = await graph(
    at,
    "MATCH (a)-[r:CAPACITY_LINK]->(b) WHERE NOT a:CapacityItem OR NOT b:CapacityItem OR a.key <> CASE WHEN r.sequence % 10 = 0 THEN 0 ELSE r.sequence % $nodes END OR b.key <> (r.sequence * 41 + 1) % $nodes RETURN count(r)",
    { nodes }
  );
  assert.equal(
    Number(invalid.rows[0][0]),
    0,
    "Every imported relationship must have its deterministic endpoints"
  );
  const allPublicNodes = Number(
    (await graph(at, "MATCH (n) WHERE NOT n:__kgos_internal RETURN count(n)")).rows[0][0]
  );
  report.verified = {
    allPublicNodes,
    at,
    nodes: countNodes,
    relationships: countEdges,
    deterministicEndpoints: true
  };
}
async function measure(name, operation, count = samples) {
  const elapsed = [];
  const succeeded = [];
  const failures = [];
  for (let number = 0; number < count; number++) {
    const started = performance.now();
    try {
      await operation(number);
      succeeded.push(performance.now() - started);
    } catch (error) {
      failures.push({ sample: number, message: error.message });
    }
    elapsed.push(performance.now() - started);
    if (failures.length >= 3) break;
  }
  report.operations[name] = {
    ...distribution(succeeded),
    attempts: distribution(elapsed),
    firstSampleMs: elapsed[0],
    subsequent: elapsed.length > 1 ? distribution(elapsed.slice(1)) : null,
    failures
  };
  await checkpoint();
}
async function writeDiagnostics(at, refs) {
  for (const count of [1, 10, 25]) {
    const target = "capacity-" + workload + "-write-" + count;
    await mutate(
      "return await evolution.branch.create(" + encode({ name: target, from: at }) + ");"
    );
    const matches = Array.from(
      { length: count },
      (_, index) =>
        "CALL () { MATCH (a) WHERE elementId(a)=$a MATCH (b) WHERE elementId(b)=$b CREATE (a)-[:CAPACITY_DIAGNOSTIC {number:" +
        index +
        "}]->(b) RETURN 1 AS done" +
        index +
        " }"
    ).join(" ");
    const parameters = { a: refs[0], b: refs[1] };
    const started = performance.now();
    try {
      await mutate(
        "return await graph.execute(" +
          encode({ branch: target, cypher: matches + " RETURN 1", params: parameters }) +
          ");"
      );
      report.operations["writeBatch" + count] = {
        sampleCount: 1,
        count,
        ms: performance.now() - started,
        status: "passed"
      };
    } catch (error) {
      report.operations["writeBatch" + count] = {
        sampleCount: 1,
        count,
        ms: performance.now() - started,
        status: "failed",
        message: error.message
      };
    }
    await checkpoint();
  }
}
async function online() {
  stage = "online";
  const at = await currentHead();
  report.onlineDataset = {
    at,
    nodes,
    relationships: workload === "dense" ? nodes * 5 : 0,
    topology: workload
  };
  if (workload === "dense") report.denseDataset = report.onlineDataset;
  else report.nodeDataset = report.onlineDataset;
  const known = await graph(
    at,
    "MATCH (n:CapacityItem) RETURN elementId(n) ORDER BY n.key LIMIT 100"
  );
  const refs = known.rows.map((row) => row[0]);
  for (const size of [1, 4, 24, 100]) {
    await measure("objectRead" + size, async () => {
      const result = await query(
        "return await object.read(" + encode({ at, refs: refs.slice(0, size) }) + ");"
      );
      assert.equal(result.results.length, size);
    });
  }
  const keyword =
    "MATCH (n) WHERE NOT n:__kgos_internal AND any(key IN keys(n) WHERE CASE WHEN n[key] IS :: STRING THEN toLower(n[key]) CONTAINS toLower($query) ELSE false END) RETURN n ORDER BY elementId(n) LIMIT 51";
  for (const [scope, domain] of [
    ["global", undefined],
    ["domain", "domain:CapacitySmall"]
  ]) {
    for (const term of ["common", "no-result-41"]) {
      await measure("keyword-" + scope + "-" + term, () =>
        graph(at, keyword, { query: term }, domain)
      );
      report.operations["profile-" + scope + "-" + term] = await graph(
        at,
        "PROFILE " + keyword,
        { query: term },
        domain
      ).catch((error) => ({ error: error.message }));
    }
  }
  await measure("fulltext", () =>
    graph(
      at,
      "CALL db.index.fulltext.queryNodes('capacity_text',$query,{limit:50}) YIELD node,score RETURN elementId(node),score",
      { query: "common" }
    )
  );
  report.profileStatistics = {
    status: "unavailable",
    reason: "Public graph.query returns columns/rows and omits the native PROFILE summary"
  };
  report.operations.semantic = {
    status: "not_configured",
    reason: "No authorized embedding Provider is configured for this isolated fixture"
  };
  await writeDiagnostics(at, refs);
  await measure(
    "sameStateDiff",
    () =>
      query(
        "return await evolution.diff(" +
          encode({ before: at, after: at, scope: "all", limit: 1 }) +
          ");"
      ),
    10
  );
  await measure(
    "historyFirstPage",
    () =>
      query(
        "return await evolution.history(" +
          encode({ root: at, scope: "knowledge", limit: 10 }) +
          ");"
      ),
    10
  );
  const patch = addObject(
    "new:knowledge-node:online",
    'labels:\n  - "CapacityProbe"\nproperties:\n  "value": "probe"\n'
  );
  await measure(
    "patch",
    async (number) => {
      const baseState = await currentHead();
      await mutate(
        "return await object.patch(" +
          encode({ branch, baseState, patch: patch.replaceAll("online", "online" + number) }) +
          ");"
      );
    },
    10
  );
}
async function workflowChecks() {
  stage = "workflows";
  const before = await currentHead();
  const basePatch = addObject(
    "new:knowledge-node:concurrent",
    'labels:\n  - "CapacityProbe"\nproperties:\n  "value": "probe"\n'
  );
  const branches = Array.from(
    { length: 8 },
    (_, index) => "capacity-" + workload + "-worker-" + index
  );
  for (const name of branches)
    await mutate("return await evolution.branch.create(" + encode({ name, from: before }) + ");");
  const concurrent = [];
  await Promise.all(
    branches.map(async (target) => {
      for (let number = 0; number < 4; number++) {
        const baseState = (
          await query("return await evolution.get(" + encode({ state: "branch/" + target }) + ");")
        ).state;
        const started = performance.now();
        await mutate(
          "return await object.patch(" +
            encode({
              branch: target,
              baseState,
              patch: basePatch.replaceAll("concurrent", "item" + number)
            }) +
            ");"
        );
        concurrent.push(performance.now() - started);
      }
    })
  );
  report.operations.independentBranchWrites = distribution(concurrent);
  const sameBranch = await Promise.all(
    Array.from({ length: 8 }, async (_, index) =>
      readMcpToolEnvelope(
        await client.callTool({
          name: "kgos_mutate",
          arguments: {
            code:
              "return await object.patch(" +
              encode({
                branch,
                baseState: before,
                patch: basePatch.replaceAll("concurrent", "compete" + index)
              }) +
              ");"
          }
        })
      )
    )
  );
  const codes = sameBranch.map((result) => result.code);
  assert.equal(codes.filter((code) => code === "ok").length, 1);
  assert.equal(codes.filter((code) => code === "STALE_BASE_STATE").length, 7);
  report.operations.sameBranchCompetition = { committed: 1, staleBaseState: 7 };
  const after = await currentHead();
  const diffBefore = report.onlineDataset.at;
  const whole = await query(
    "return await evolution.diff(" +
      encode({ before: diffBefore, after, scope: "knowledge", limit: 100 }) +
      ");"
  );
  const pages = [];
  let cursor;
  do {
    const page = await query(
      "return await evolution.diff(" +
        encode({
          before: diffBefore,
          after,
          scope: "knowledge",
          limit: 1,
          ...(cursor ? { cursor } : {})
        }) +
        ");"
    );
    pages.push(...page.items);
    cursor = page.cursor;
  } while (cursor);
  assert.deepEqual(pages, whole.items);
  report.operations.diffPagination = { pages: pages.length, equalToFullPage: true };
  const abort = new AbortController();
  const timer = setTimeout(() => abort.abort(), 100);
  const started = performance.now();
  let clientAbortObserved = false;
  try {
    await fetch("http://127.0.0.1:" + port + "/api/v1/graph/query", {
      method: "POST",
      headers: { Authorization: "Bearer " + token, "Content-Type": "application/json" },
      signal: abort.signal,
      body: encode({
        at: after,
        cypher: "UNWIND range(1,10000) AS a UNWIND range(1,10000) AS b RETURN sum(a*b)"
      })
    });
  } catch (error) {
    clientAbortObserved = error.name === "AbortError";
  } finally {
    clearTimeout(timer);
  }
  assert.ok(clientAbortObserved, "Long read must exercise client disconnect");
  assert.equal(await currentHead(), after);
  report.operations.readCancellation = {
    clientAbortObserved,
    recoveryMs: performance.now() - started,
    headUnchanged: true
  };
  await checkpoint();
}
async function restart(complete = true) {
  stage = "restart";
  const before = await currentHead();
  await checkpoint();
  await disconnect();
  const started = performance.now();
  await docker("kill", "--signal", "KILL", container);
  await docker("start", container);
  await ready();
  await connect();
  assert.equal(await currentHead(), before);
  const firstReadStarted = performance.now();
  const firstRead = await query(
    "return await object.read(" + encode({ at: before, refs: [report.firstFixtureRef] }) + ");"
  );
  assert.equal(firstRead.results[0].value.properties.key, 0);
  const firstReadMs = performance.now() - firstReadStarted;
  if (complete) await verifyCounts(before);
  else
    assert.equal(
      Number((await graph(before, "MATCH (n:CapacityItem) RETURN count(n)")).rows[0][0]),
      nodes
    );
  report.nodeVerified = { at: before, nodes };
  report.restart = {
    firstReadMs,
    ms: performance.now() - started,
    headUnchanged: true,
    verifiedCounts: true
  };
  await checkpoint();
}
try {
  await initialize();
  await model();
  await importGraph();
  await restart();
  report.result = [report.operations, report.nodeOperations ?? {}]
    .flatMap(Object.values)
    .some((result) => result.failures?.length || result.status === "failed")
    ? "partial"
    : "passed";
} catch (error) {
  report.result = "failed";
  report.failure = { stage, message: error.message };
  if (hasContainer) {
    report.containerState = JSON.parse(
      await docker("inspect", container, "--format", "{{json .State}}").catch(() => "null")
    );
    await checkpoint().catch(() => undefined);
    if (
      report.containerState &&
      (!report.containerState.Running || report.containerState.OOMKilled)
    ) {
      await disconnect();
      const recoveryStarted = performance.now();
      try {
        if (report.containerState.Running) await docker("stop", "--time", "1", container);
        await docker("start", container);
        await ready();
        await connect();
        report.failureRecovery = { restarted: true, ms: performance.now() - recoveryStarted };
      } catch (recoveryError) {
        report.failureRecovery = { restarted: false, message: recoveryError.message };
      }
    }
    report.lastObserved = await currentHead()
      .then(async (at) => ({
        at,
        nodes: Number((await graph(at, "MATCH (n:CapacityItem) RETURN count(n)")).rows[0][0]),
        relationships: Number(
          (await graph(at, "MATCH ()-[r:CAPACITY_LINK]->() RETURN count(r)")).rows[0][0]
        )
      }))
      .catch(() => ({ status: "unavailable" }));
    if (report.failureRecovery?.restarted) await checkpoint().catch(() => undefined);
  }
  if (report.nodeImport && !report.restart)
    await restart(false).catch((recoveryError) => {
      report.restartFailure = recoveryError.message;
    });
  process.exitCode = 1;
} finally {
  report.finishedAt = new Date().toISOString();
  await save();
  await disconnect();
  if (hasContainer) await docker("rm", "-f", container).catch(() => undefined);
  if (hasVolume) await docker("volume", "rm", "-f", volume).catch(() => undefined);
  console.log(
    JSON.stringify({
      result: report.result,
      report: output,
      failure: report.failure,
      verified: report.verified
    })
  );
}
