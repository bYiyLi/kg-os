# EvolutionDiffRequest

Compare two States in a requested public change scope.

```ts
export interface EvolutionDiffRequest {
  /** StateRef resolved to the immutable before-Snapshot. */
  before: StateRef;
  /** StateRef resolved to the immutable after-Snapshot. */
  after: StateRef;
  /** Public history/diff scope: all, ontology, knowledge or object. */
  scope: string;
  /** When scope=object, provide an anchor State and canonical public Object ref. */
  object?: EvolutionObjectFilter;
  /** Maximum number of items on this page. Must satisfy the server's method-specific range. */
  limit?: number;
  /** Opaque continuation token returned by a preceding page; reuse the same query context. */
  cursor?: string;
}
```

## Related types

- `sdk/types/EvolutionObjectFilter.md`
- `sdk/types/StateRef.md`
