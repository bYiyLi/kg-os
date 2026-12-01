# ObjectTextReadResult

Canonical text results pinned to one State.

```ts
export interface ObjectTextReadResult {
  /** Resolved immutable Commit reference. Returned values use commit/<64-lowercase-hex>. */
  state: ResolvedState;
  /** Requested canonical editable Object YAML bodies in the same pinned Snapshot. */
  results: ObjectTextReadItem[];
}
```

## Related types

- `sdk/types/ObjectTextReadItem.md`
- `sdk/types/ResolvedState.md`
