# evolution.merge.finalize

**Write — kgos_mutate only**

Finalize a Merge Session using its current revision; may fast-forward or create a Commit.

## Signature

```ts
evolution.merge.finalize(request: MergeFinalizeRequest): Promise<MergeFinalizeResult>
```

## Constraints

Use the observed Merge Session revision. The Session may be stale after other changes. An actual new merge Commit accepts optional message per guides/evolution.md; fast-forward/up-to-date cannot replace existing Commit messages.

## Input and return types

- Request: `sdk/types/MergeFinalizeRequest.md`
- Return type: `sdk/types/MergeFinalizeResult.md`

**Before writing:** Verify authorization and the target/revision. Read `guides/errors.md` if its transaction and recovery contract is not already known for this connection/version. Earlier writes may persist after failure or cancellation.

## Example for kgos_mutate

```js
const s = await evolution.merge.get({ session: "<session-id>" });
return await evolution.merge.finalize({ session: s.session, expectedRevision: s.revision });
```

## Related guides

Use the separate `kgos_docs` Tool with its `paths` array; reuse documents already read for this connection/version.
For task context, read `guides/evolution.md` as needed.
