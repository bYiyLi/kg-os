# evolution.branch.create

**Write — kgos_mutate only**

Create a Branch from a specified existing State. Name the world's actual purpose, respect valid user-chosen names and check collisions; see guides/evolution.md. This method does not create a Commit or accept message.

## Signature

```ts
evolution.branch.create(request: BranchCreateRequest): Promise<BranchMutationResult>
```

## Input and return types

- Request: `sdk/types/BranchCreateRequest.md`
- Return type: `sdk/types/BranchMutationResult.md`

**Before writing:** Verify authorization and the target/revision. Read `guides/errors.md` if its transaction and recovery contract is not already known for this connection/version. Earlier writes may persist after failure or cancellation.

## Example for kgos_mutate

```js
return await evolution.branch.create({ name: "<new-branch>", from: "branch/main" });
```

## Related guides

Use the separate `kgos_docs` Tool with its `paths` array; reuse documents already read for this connection/version.
For task context, read `guides/evolution.md` as needed.
