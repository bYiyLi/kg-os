# TagMutationResult

Result of a Tag reference update.

```ts
export interface TagMutationResult {
  /** Name of this Branch, Tag, or public resource. */
  name: string;
  /** Resolved immutable Commit reference. Returned values use commit/<64-lowercase-hex>. */
  state?: ResolvedState;
  /** Prior resolved Commit reference, if an existing ref moved. */
  previousState?: ResolvedState;
}
```

## Related types

- `sdk/types/ResolvedState.md`
