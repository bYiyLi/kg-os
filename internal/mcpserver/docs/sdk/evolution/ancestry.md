# evolution.ancestry

**Read — kgos_query / kgos_mutate**

Read a paginated ancestor DAG from a Branch or Commit.

## Signature

```ts
evolution.ancestry(request: EvolutionAncestryRequest): Promise<EvolutionAncestryResult>
```

## Input and return types

- Request: `sdk/types/EvolutionAncestryRequest.md`
- Return type: `sdk/types/EvolutionAncestryResult.md`

## Example for kgos_query

```js
return await evolution.ancestry({ root: "branch/main", limit: 20 });
```

## Related guides

Use the separate `kgos_docs` Tool with its `paths` array; reuse documents already read for this connection/version.
For task context, read `guides/evolution.md` as needed.
For failures, see `guides/errors.md`.
