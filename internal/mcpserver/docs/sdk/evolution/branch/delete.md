# evolution.branch.delete

**Write — kgos_mutate only**

Delete a Branch reference, not its immutable Commit history.

## Signature

```ts
evolution.branch.delete(request: BranchDeleteRequest): Promise<BranchMutationResult>
```

## Input and return types

- Request: `sdk/types/BranchDeleteRequest.md`
- Return type: `sdk/types/BranchMutationResult.md`

**Before writing:** Verify authorization and the target/revision. Read `guides/errors.md` if its transaction and recovery contract is not already known for this connection/version. Earlier writes may persist after failure or cancellation.

## Example for kgos_mutate

```js
return await evolution.branch.delete({ name: "<target-branch>" });
```

## Related guides

Use the separate `kgos_docs` Tool with its `paths` array; reuse documents already read for this connection/version.
For task context, read `guides/evolution.md` as needed.
