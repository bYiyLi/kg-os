# StateClearDataRequest

Remove mutable State Data attached to a Commit.

```ts
export interface StateClearDataRequest {
  /** StateRef to the existing Commit whose mutable sidecar Data is cleared. */
  state: StateRef;
}
```

## Related types

- `sdk/types/StateRef.md`
