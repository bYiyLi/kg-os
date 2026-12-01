# StateSummary

Immutable Commit identity, parents, author/message and UTC microsecond timestamp.

```ts
export interface StateSummary {
  /** Resolved immutable Commit reference. Returned values use commit/<64-lowercase-hex>. */
  state: ResolvedState;
  /** Immutable parent Commit references in ancestry order. */
  parents: ResolvedState[];
  /** Optional author text preserved as Commit metadata when a Commit is created. */
  author?: string;
  /** Optional Commit message: describe the post-change world and actual delta per guides/evolution.md; not every operation creates a Commit. */
  message?: string;
  /** Commit timestamp in UTC Unix epoch microseconds, not a Date string. */
  committedAt: number;
}
```

## Related types

- `sdk/types/ResolvedState.md`
