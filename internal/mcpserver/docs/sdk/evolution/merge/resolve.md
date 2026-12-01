# evolution.merge.resolve

**Write — kgos_mutate only**

Apply conflict resolutions using the observed Session revision.

## Signature

```ts
evolution.merge.resolve(request: MergeResolveRequest): Promise<MergeSession>
```

## Constraints

Use the current Merge Session revision, and choose resolutions based on the observed conflicts; 'ours' is only an illustrative choice.

## Input and return types

- Request: `sdk/types/MergeResolveRequest.md`
- Return type: `sdk/types/MergeSession.md`

**Before writing:** Verify authorization and the target/revision. Read `guides/errors.md` if its transaction and recovery contract is not already known for this connection/version. Earlier writes may persist after failure or cancellation.

## Example for kgos_mutate

```js
const s = await evolution.merge.get({ session: "<session-id>" });
return await evolution.merge.resolve({
  session: s.session,
  expectedRevision: s.revision,
  resolutions: [{ conflictId: "<conflict-id>", choice: "ours" }]
});
```

## Related guides

Use the separate `kgos_docs` Tool with its `paths` array; reuse documents already read for this connection/version.
For task context, read `guides/evolution.md` as needed.
