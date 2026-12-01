# evolution.state.create

**Write — kgos_mutate only**

Create a new Commit/State on an existing Branch, even without graph changes.

## Signature

```ts
evolution.state.create(request: StateCreateRequest): Promise<StateCreateResult>
```

## Constraints

Creates a Commit even without graph changes. Use optional message per guides/evolution.md and read back via evolution.get; never make an empty Commit just to repair an old message.

## Input and return types

- Request: `sdk/types/StateCreateRequest.md`
- Return type: `sdk/types/StateCreateResult.md`

**Before writing:** Verify authorization and the target/revision. Read `guides/errors.md` if its transaction and recovery contract is not already known for this connection/version. Earlier writes may persist after failure or cancellation.

## Example for kgos_mutate

```js
return await evolution.state.create({ branch: "<target-branch>", message: "Create a checkpoint" });
```

## Related guides

Use the separate `kgos_docs` Tool with its `paths` array; reuse documents already read for this connection/version.
For task context, read `guides/evolution.md` as needed.
