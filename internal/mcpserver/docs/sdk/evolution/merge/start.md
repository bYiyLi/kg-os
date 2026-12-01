# evolution.merge.start

**Write — kgos_mutate only**

Start a Merge Session for an existing target Branch and source State.

## Signature

```ts
evolution.merge.start(request: MergeStartRequest): Promise<MergeSession>
```

## Input and return types

- Request: `sdk/types/MergeStartRequest.md`
- Return type: `sdk/types/MergeSession.md`

**Before writing:** Verify authorization and the target/revision. Read `guides/errors.md` if its transaction and recovery contract is not already known for this connection/version. Earlier writes may persist after failure or cancellation.

## Example for kgos_mutate

```js
return await evolution.merge.start({ branch: "<target-branch>", source: "branch/main" });
```

## Related guides

Use the separate `kgos_docs` Tool with its `paths` array; reuse documents already read for this connection/version.
For task context, read `guides/evolution.md` as needed.
