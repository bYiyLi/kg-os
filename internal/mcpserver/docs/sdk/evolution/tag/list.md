# evolution.tag.list

**Read — kgos_query / kgos_mutate**

List Tag names and their current States.

## Signature

```ts
evolution.tag.list(): Promise<EvolutionRefListResult>
```

## Input and return types

- Request: no request argument
- Return type: `sdk/types/EvolutionRefListResult.md`

## Example for kgos_query

```js
return await evolution.tag.list();
```

## Related guides

Use the separate `kgos_docs` Tool with its `paths` array; reuse documents already read for this connection/version.
For task context, read `guides/evolution.md` as needed.
For failures, see `guides/errors.md`.
