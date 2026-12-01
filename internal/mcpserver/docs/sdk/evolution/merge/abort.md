# evolution.merge.abort

**Write — kgos_mutate only**

Abort an unfinished Merge Session at its current revision.

## Signature

```ts
evolution.merge.abort(request: MergeAbortRequest): Promise<MergeAbortResult>
```

## Constraints

Use the observed Merge Session revision. Aborting a Session does not undo previous commits.

## Input and return types

- Request: `sdk/types/MergeAbortRequest.md`
- Return type: `sdk/types/MergeAbortResult.md`

**Before writing:** Verify authorization and the target/revision. Read `guides/errors.md` if its transaction and recovery contract is not already known for this connection/version. Earlier writes may persist after failure or cancellation.

## Example for kgos_mutate

```js
const s = await evolution.merge.get({ session: "<session-id>" });
return await evolution.merge.abort({ session: s.session, expectedRevision: s.revision });
```

## Related guides

Use the separate `kgos_docs` Tool with its `paths` array; reuse documents already read for this connection/version.
For task context, read `guides/evolution.md` as needed.
