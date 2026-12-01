# StateClearDataResult

Commit whose mutable State Data was removed.

```ts
export interface StateClearDataResult {
  /** Resolved immutable Commit reference. Returned values use commit/<64-lowercase-hex>. */
  state: ResolvedState;
}
```

## Related types

- `sdk/types/ResolvedState.md`
