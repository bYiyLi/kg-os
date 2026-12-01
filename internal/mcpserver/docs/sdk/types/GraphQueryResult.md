# GraphQueryResult

Column-oriented schema and fully materialized Cypher rows at a resolved State.

```ts
export interface GraphQueryResult {
  /** Resolved immutable Commit reference. Returned values use commit/<64-lowercase-hex>. */
  state: ResolvedState;
  /** Column names in result order; each row uses the corresponding positions. */
  columns: string[];
  /** Materialized rows in column order; prefer streaming for large result sets. */
  rows: JsonValue[][];
}
```

## Related types

- `sdk/types/JsonValue.md`
- `sdk/types/ResolvedState.md`
