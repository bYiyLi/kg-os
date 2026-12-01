# EvolutionHistoryResult

Paginated history entries for a pinned root.

```ts
export interface EvolutionHistoryResult {
  /** Resolved immutable Commit from which history was read. */
  root: ResolvedState;
  /** Items returned for this result or page. */
  items: EvolutionHistoryEntry[];
  /** Opaque continuation token returned by a preceding page; reuse the same query context. */
  cursor?: string;
}
```

## Related types

- `sdk/types/EvolutionHistoryEntry.md`
- `sdk/types/ResolvedState.md`
