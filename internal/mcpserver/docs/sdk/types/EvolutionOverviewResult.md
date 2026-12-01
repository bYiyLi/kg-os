# EvolutionOverviewResult

Default Branch and its currently resolved State.

```ts
export interface EvolutionOverviewResult {
  /** Current default Branch name (not a StateRef). */
  defaultBranch: string;
  /** Resolved immutable Commit reference. Returned values use commit/<64-lowercase-hex>. */
  state: ResolvedState;
}
```

## Related types

- `sdk/types/ResolvedState.md`
