# EvolutionDiffResult

Paginated public change set between two resolved States.

```ts
export interface EvolutionDiffResult {
  /** Resolved immutable Commit for the before-Snapshot. */
  before: ResolvedState;
  /** Resolved immutable Commit for the after-Snapshot. */
  after: ResolvedState;
  /** Items returned for this result or page. */
  items: EvolutionChange[];
  /** Opaque continuation token returned by a preceding page; reuse the same query context. */
  cursor?: string;
}
```

## Related types

- `sdk/types/EvolutionChange.md`
- `sdk/types/ResolvedState.md`
