# evolution.merge.list

**Read — kgos_query / kgos_mutate**

List Merge Sessions with optional pagination.

## Signature

```ts
evolution.merge.list(request?: MergeListRequest): Promise<MergeListResult>
```

## Input and return types

- Request: `sdk/types/MergeListRequest.md`
- Return type: `sdk/types/MergeListResult.md`

## Example for kgos_query

```js
return await evolution.merge.list({ limit: 20 });
```

## Related guides

Use the separate `kgos_docs` Tool with its `paths` array; reuse documents already read for this connection/version.
For task context, read `guides/evolution.md` as needed.
For failures, see `guides/errors.md`.
