# evolution.state.setData

**Write — kgos_mutate only**

Replace the mutable JSON State Data on an existing State; no new Commit.

## Signature

```ts
evolution.state.setData(request: StateSetDataRequest): Promise<StateSetDataResult>
```

## Constraints

State Data is a mutable annotation keyed by Commit, shared by all Branches pointing at it. Change only a Commit exclusively created for this purpose; do not modify a shared/default Branch Commit for testing.

## Input and return types

- Request: `sdk/types/StateSetDataRequest.md`
- Return type: `sdk/types/StateSetDataResult.md`

**Before writing:** Verify authorization and the target/revision. Read `guides/errors.md` if its transaction and recovery contract is not already known for this connection/version. Earlier writes may persist after failure or cancellation.

## Example for kgos_mutate

```js
const { state } = await evolution.state.create({
  branch: "<isolated-test-branch>",
  message: "Create test-only state"
});
return await evolution.state.setData({ state, data: { note: "reviewed" } });
```

## Related guides

Use the separate `kgos_docs` Tool with its `paths` array; reuse documents already read for this connection/version.
For task context, read `guides/evolution.md` as needed.
