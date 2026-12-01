# evolution.state.clearData

**Write — kgos_mutate only**

Remove a State's mutable Data annotation; no new Commit.

## Signature

```ts
evolution.state.clearData(request: StateClearDataRequest): Promise<StateClearDataResult>
```

## Constraints

Only clear Data on a Commit exclusively created for this purpose; shared/default Branch Commits may carry State Data used elsewhere.

## Input and return types

- Request: `sdk/types/StateClearDataRequest.md`
- Return type: `sdk/types/StateClearDataResult.md`

**Before writing:** Verify authorization and the target/revision. Read `guides/errors.md` if its transaction and recovery contract is not already known for this connection/version. Earlier writes may persist after failure or cancellation.

## Example for kgos_mutate

```js
const { state } = await evolution.state.create({
  branch: "<isolated-test-branch>",
  message: "Create test-only state"
});
await evolution.state.setData({ state, data: { note: "temporary" } });
return await evolution.state.clearData({ state });
```

## Related guides

Use the separate `kgos_docs` Tool with its `paths` array; reuse documents already read for this connection/version.
For task context, read `guides/evolution.md` as needed.
