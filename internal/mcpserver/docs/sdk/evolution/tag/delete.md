# evolution.tag.delete

**Write — kgos_mutate only**

Remove a Tag reference without deleting the underlying Commit.

## Signature

```ts
evolution.tag.delete(request: TagDeleteRequest): Promise<TagMutationResult>
```

## Input and return types

- Request: `sdk/types/TagDeleteRequest.md`
- Return type: `sdk/types/TagMutationResult.md`

**Before writing:** Verify authorization and the target/revision. Read `guides/errors.md` if its transaction and recovery contract is not already known for this connection/version. Earlier writes may persist after failure or cancellation.

## Example for kgos_mutate

```js
return await evolution.tag.delete({ name: "<target-tag>" });
```

## Related guides

Use the separate `kgos_docs` Tool with its `paths` array; reuse documents already read for this connection/version.
For task context, read `guides/evolution.md` as needed.
