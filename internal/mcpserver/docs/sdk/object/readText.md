# object.readText

**Read — kgos_query / kgos_mutate**

Read canonical editable Object text by Ref at a State.

## Signature

```ts
object.readText(request: ObjectReadRequest): Promise<ObjectTextReadResult>
```

## Input and return types

- Request: `sdk/types/ObjectReadRequest.md`
- Return type: `sdk/types/ObjectTextReadResult.md`

## Example for kgos_query

```js
return await object.readText({ at: "branch/main", refs: ["node:Person"] });
```

## Related guides

Use the separate `kgos_docs` Tool with its `paths` array; reuse documents already read for this connection/version.
For task context, read `guides/reading.md` as needed.
For failures, see `guides/errors.md`.
