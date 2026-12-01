# BranchCreateRequest

Create a Branch pointing at an existing Commit/Branch/Tag StateRef.

```ts
export interface BranchCreateRequest {
  /** Name of this Branch, Tag, or public resource. */
  name: string;
  /** Source StateRef for creating the Branch; write branch/main, not main. */
  from: StateRef;
}
```

## Related types

- `sdk/types/StateRef.md`
