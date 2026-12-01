# StateSetDataRequest

Change mutable State Data without changing the immutable graph/Commit.

```ts
export interface StateSetDataRequest {
  /** StateRef to the existing Commit whose mutable sidecar Data is updated. */
  state: StateRef;
  /** JSON-compatible mutable State Data; not part of the versioned graph snapshot. */
  data: JsonValue;
}
```

## Related types

- `sdk/types/JsonValue.md`
- `sdk/types/StateRef.md`
