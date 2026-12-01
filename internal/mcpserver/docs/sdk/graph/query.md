# graph.query

**Read — kgos_query / kgos_mutate**

Execute a read-only Cypher query at a State.

## Signature

```ts
graph.query(request: GraphQueryRequest): Promise<GraphQueryResult>
```

## Input and return types

- Request: `sdk/types/GraphQueryRequest.md`
- Return type: `sdk/types/GraphQueryResult.md`

## Example for kgos_query

```js
return await graph.query({ at: "branch/main", cypher: "MATCH (n) RETURN n LIMIT 10" });
```

## Related guides

Use the separate `kgos_docs` Tool with its `paths` array; reuse documents already read for this connection/version.
For task context, read `guides/graph.md` as needed.
For failures, see `guides/errors.md`.
