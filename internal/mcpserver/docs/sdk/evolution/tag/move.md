# evolution.tag.move

**Write — kgos_mutate only**

Move an existing Tag to another State.

## Signature

```ts
evolution.tag.move(request: TagMoveRequest): Promise<TagMutationResult>
```

## Input and return types

- Request: `sdk/types/TagMoveRequest.md`
- Return type: `sdk/types/TagMutationResult.md`

**Before writing:** Verify authorization and the target/revision. Read `guides/errors.md` if its transaction and recovery contract is not already known for this connection/version. Earlier writes may persist after failure or cancellation.

## Example for kgos_mutate

```js
return await evolution.tag.move({ name: "<existing-tag>", target: "branch/main" });
```

## Related guides

Use the separate `kgos_docs` Tool with its `paths` array; reuse documents already read for this connection/version.
For task context, read `guides/evolution.md` as needed.
