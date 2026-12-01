# ontology.patch

**Write — kgos_mutate only**

Apply an Ontology-scoped Git Extended Diff to a Branch.

## Signature

```ts
ontology.patch(request: PatchRequest): Promise<PatchResult>
```

## Constraints

Use the observed baseState and canonical editable Object text to construct the patch. Optional new Commit messages follow guides/evolution.md: describe the world's known purpose and actual change, then read back the returned State.

## Input and return types

- Request: `sdk/types/PatchRequest.md`
- Return type: `sdk/types/PatchResult.md`

**Before writing:** Verify authorization and the target/revision. Read `guides/errors.md` if its transaction and recovery contract is not already known for this connection/version. Earlier writes may persist after failure or cancellation.

## Example for kgos_mutate

```js
const branch = "<authorized-target-branch>";
const { state } = await evolution.get({ state: `branch/${branch}` });
return await ontology.patch({ branch, baseState: state, patch: "<git-extended-diff>" });
```

## Related guides

Use the separate `kgos_docs` Tool with its `paths` array; reuse documents already read for this connection/version.
For task context, read `guides/ontology.md` as needed.
