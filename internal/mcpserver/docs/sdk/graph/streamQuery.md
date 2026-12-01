# graph.streamQuery

**Read — kgos_query / kgos_mutate**

Stream read-only Cypher columns, rows, and final summary.

## Signature

```ts
graph.streamQuery(request: GraphQueryRequest): AsyncGenerator<GraphStreamEvent, void, void>
```

## Input and return types

- Request: `sdk/types/GraphQueryRequest.md`
- Return type: `sdk/types/GraphStreamEvent.md`

## Example for kgos_query

```js
const rows = [];
for await (const event of graph.streamQuery({
  at: "branch/main",
  cypher: "MATCH (n) RETURN n LIMIT 10"
})) {
  if (event.type === "row") rows.push(event.row);
}
return rows;
```

## Related guides

Use the separate `kgos_docs` Tool with its `paths` array; reuse documents already read for this connection/version.
For task context, read `guides/graph.md` as needed.
Before consuming a stream, know the completion and cancellation contract in `guides/errors.md`.
