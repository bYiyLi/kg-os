# TagMoveRequest

Move an existing Tag to an existing State.

```ts
export interface TagMoveRequest {
  /** Name of this Branch, Tag, or public resource. */
  name: string;
  /** Existing target StateRef (commit, branch, or tag) for a Tag. */
  target: StateRef;
}
```

## Related types

- `sdk/types/StateRef.md`
