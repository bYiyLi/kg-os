# evolution.merge.get

**Read — kgos_query / kgos_mutate**

Read the current status and revision of a Merge Session.

## Signature

```ts
evolution.merge.get(request: MergeGetRequest): Promise<MergeSession>
```

## Input and return types

- Request: `sdk/types/MergeGetRequest.md`
- Return type: `sdk/types/MergeSession.md`

## Example for kgos_query

```js
return await evolution.merge.get({ session: "<session-id>" });
```

## Related guides

Use the separate `kgos_docs` Tool with its `paths` array; reuse documents already read for this connection/version.
For task context, read `guides/evolution.md` as needed.
For failures, see `guides/errors.md`.
