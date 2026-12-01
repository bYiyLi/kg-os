# MergeListResult

Paginated Merge Session headers.

```ts
export interface MergeListResult {
  /** Items returned for this result or page. */
  items: MergeSessionSummary[];
  /** Opaque continuation token returned by a preceding page; reuse the same query context. */
  cursor?: string;
}
```

## Related types

- `sdk/types/MergeSessionSummary.md`
