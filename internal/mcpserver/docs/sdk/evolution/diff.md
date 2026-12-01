# evolution.diff

**Read — kgos_query / kgos_mutate**

Compare public changes between two immutable States.

## Signature

```ts
evolution.diff(request: EvolutionDiffRequest): Promise<EvolutionDiffResult>
```

## Constraints

scope is all, ontology, knowledge, or object. For object scope, supply an object filter with anchorState and ref.

## Input and return types

- Request: `sdk/types/EvolutionDiffRequest.md`
- Return type: `sdk/types/EvolutionDiffResult.md`

## Example for kgos_query

```js
return await evolution.diff({ before: "branch/main", after: "branch/main", scope: "all" });
```

## Related guides

Use the separate `kgos_docs` Tool with its `paths` array; reuse documents already read for this connection/version.
For task context, read `guides/evolution.md` as needed.
For failures, see `guides/errors.md`.
