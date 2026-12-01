# graph.streamExecute

**Write — kgos_mutate only**

Stream Cypher execution on a writable Branch.

## Signature

```ts
graph.streamExecute(request: GraphExecuteRequest): AsyncGenerator<GraphStreamEvent, void, void>
```

## Constraints

Rows or columns alone do not confirm success; inspect the terminal summary or error. For new Commit messages follow guides/evolution.md and read back the State.

## Input and return types

- Request: `sdk/types/GraphExecuteRequest.md`
- Return type: `sdk/types/GraphStreamEvent.md`

**Before writing:** Verify authorization and the target/revision. Read `guides/errors.md` if its transaction and recovery contract is not already known for this connection/version. Earlier writes may persist after failure or cancellation.

## Example for kgos_mutate

```js
const events = [];
for await (const event of graph.streamExecute({
  branch: "<target-branch>",
  cypher: "MATCH (n) RETURN count(n)"
}))
  events.push(event);
return events;
```

## Related guides

Use the separate `kgos_docs` Tool with its `paths` array; reuse documents already read for this connection/version.
For task context, read `guides/graph.md` as needed.
Before consuming a stream, know the completion and cancellation contract in `guides/errors.md`.
