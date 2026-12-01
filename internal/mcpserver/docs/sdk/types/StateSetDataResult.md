# StateSetDataResult

Updated mutable State Data for the referenced Commit.

```ts
export interface StateSetDataResult {
  /** Resolved immutable Commit reference. Returned values use commit/<64-lowercase-hex>. */
  state: ResolvedState;
  /** JSON-compatible mutable State Data; not part of the versioned graph snapshot. */
  data: JsonValue;
}
```

## Related types

- `sdk/types/JsonValue.md`
- `sdk/types/ResolvedState.md`
