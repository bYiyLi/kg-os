# EvolutionRefItem

Named Branch or Tag and its current resolved Commit.

```ts
export interface EvolutionRefItem {
  /** Name of this Branch, Tag, or public resource. */
  name: string;
  /** Resolved immutable Commit reference. Returned values use commit/<64-lowercase-hex>. */
  state: ResolvedState;
}
```

## Related types

- `sdk/types/ResolvedState.md`
