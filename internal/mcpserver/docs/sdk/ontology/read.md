# ontology.read

**Read — kgos_query / kgos_mutate**

Read Ontology overview, domains, or definitions at a State.

## Signature

```ts
ontology.read(request: OntologyReadRequest): Promise<OntologyReadResult>
```

## Input and return types

- Request: `sdk/types/OntologyReadRequest.md`
- Return type: `sdk/types/OntologyReadResult.md`

## Example for kgos_query

```js
return await ontology.read({ at: "branch/main" });
```

## Related guides

Use the separate `kgos_docs` Tool with its `paths` array; reuse documents already read for this connection/version.
For task context, read `guides/reading.md` as needed.
For failures, see `guides/errors.md`.
