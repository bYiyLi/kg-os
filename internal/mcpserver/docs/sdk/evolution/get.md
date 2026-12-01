# evolution.get

**Read — kgos_query / kgos_mutate**

Inspect one State's metadata, consistency, and State Data.

## Signature

```ts
evolution.get(request: EvolutionGetRequest): Promise<EvolutionGetResult>
```

## Input and return types

- Request: `sdk/types/EvolutionGetRequest.md`
- Return type: `sdk/types/EvolutionGetResult.md`

## Example for kgos_query

```js
return await evolution.get({ state: "branch/main" });
```

## Related guides

Use the separate `kgos_docs` Tool with its `paths` array; reuse documents already read for this connection/version.
For task context, read `guides/evolution.md` as needed.
For failures, see `guides/errors.md`.
