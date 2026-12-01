# MergeStartRequest

Start a Merge Session against the current Head of a Branch.

```ts
export interface MergeStartRequest {
  /** Existing target Branch name; a plain Branch name, not branch/<name>. */
  branch: string;
  /** StateRef to merge into the target Branch. */
  source: StateRef;
}
```

## Related types

- `sdk/types/StateRef.md`
