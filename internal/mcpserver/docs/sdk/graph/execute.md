# graph.execute

**Write — kgos_mutate only**

Execute Cypher on a writable Branch; its effect depends on the statement.

## Signature

```ts
graph.execute(request: GraphExecuteRequest): Promise<GraphExecuteResult>
```

## Constraints

Cypher is passed through unchanged. Execute does not guarantee a new Commit; when an authorized write creates one, use optional message per guides/evolution.md and verify its State.

## Input and return types

- Request: `sdk/types/GraphExecuteRequest.md`
- Return type: `sdk/types/GraphExecuteResult.md`

**Before writing:** Verify authorization and the target/revision. Read `guides/errors.md` if its transaction and recovery contract is not already known for this connection/version. Earlier writes may persist after failure or cancellation.

## Example for kgos_mutate

```js
return await graph.execute({
  branch: "<target-branch>",
  cypher: "MATCH (n) RETURN count(n) AS count"
});
```

## Related guides

Use the separate `kgos_docs` Tool with its `paths` array; reuse documents already read for this connection/version.
For task context, read `guides/graph.md` as needed.
