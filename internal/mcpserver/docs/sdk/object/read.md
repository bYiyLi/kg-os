# object.read

**Read — kgos_query / kgos_mutate**

Read public Ontology or Knowledge Objects by Ref at a State.

## Signature

```ts
object.read(request: ObjectReadRequest): Promise<ObjectReadResult>
```

## Input and return types

- Request: `sdk/types/ObjectReadRequest.md`
- Return type: `sdk/types/ObjectReadResult.md`

## Example for kgos_query

```js
return await object.read({ at: "branch/main", refs: ["node:Person"] });
```

## Related guides

Use the separate `kgos_docs` Tool with its `paths` array; reuse documents already read for this connection/version.
For task context, read `guides/reading.md` as needed.
For failures, see `guides/errors.md`.
