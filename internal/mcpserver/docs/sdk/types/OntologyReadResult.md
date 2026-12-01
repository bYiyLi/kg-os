# OntologyReadResult

Ontology results resolved from the same immutable State.

```ts
export interface OntologyReadResult {
  /** Resolved immutable Commit reference. Returned values use commit/<64-lowercase-hex>. */
  state: ResolvedState;
  /** Requested Ontology views, Domain summaries or Definition views at the same State. */
  results: OntologyReadItem[];
}
```

## Related types

- `sdk/types/OntologyReadItem.md`
- `sdk/types/ResolvedState.md`
