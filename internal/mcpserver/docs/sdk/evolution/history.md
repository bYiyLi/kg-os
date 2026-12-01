# evolution.history

**Read — kgos_query / kgos_mutate**

Read public changes reachable from a State with scope filtering.

## Signature

```ts
evolution.history(request: EvolutionHistoryRequest): Promise<EvolutionHistoryResult>
```

## Constraints

scope is all, ontology, knowledge, or object. For object scope, supply an object filter with anchorState and ref.

## Input and return types

- Request: `sdk/types/EvolutionHistoryRequest.md`
- Return type: `sdk/types/EvolutionHistoryResult.md`

## Example for kgos_query

```js
return await evolution.history({ root: "branch/main", scope: "all", limit: 20 });
```

## Related guides

Use the separate `kgos_docs` Tool with its `paths` array; reuse documents already read for this connection/version.
For task context, read `guides/evolution.md` as needed.
For failures, see `guides/errors.md`.
