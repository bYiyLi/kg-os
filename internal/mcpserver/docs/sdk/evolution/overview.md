# evolution.overview

**Read — kgos_query / kgos_mutate**

Resolve the default Branch and current State.

## Signature

```ts
evolution.overview(): Promise<EvolutionOverviewResult>
```

## Input and return types

- Request: no request argument
- Return type: `sdk/types/EvolutionOverviewResult.md`

## Example for kgos_query

```js
return await evolution.overview();
```

## Related guides

Use the separate `kgos_docs` Tool with its `paths` array; reuse documents already read for this connection/version.
For task context, read `guides/evolution.md` as needed.
For failures, see `guides/errors.md`.
