# evolution.merge.conflicts

**Read — kgos_query / kgos_mutate**

Read paginated Merge conflicts and the current Session revision.

## Signature

```ts
evolution.merge.conflicts(request: MergeConflictsRequest): Promise<MergeConflictsResult>
```

## Input and return types

- Request: `sdk/types/MergeConflictsRequest.md`
- Return type: `sdk/types/MergeConflictsResult.md`

## Example for kgos_query

```js
return await evolution.merge.conflicts({ session: "<session-id>", limit: 20 });
```

## Related guides

Use the separate `kgos_docs` Tool with its `paths` array; reuse documents already read for this connection/version.
For task context, read `guides/evolution.md` as needed.
For failures, see `guides/errors.md`.
