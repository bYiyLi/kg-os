# CreatedObject

Alias-to-ref mapping for newly created Objects in a Patch.

```ts
export interface CreatedObject {
  /** Request-local alias assigned to a newly created Object. */
  alias: string;
  /** Public KG OS Object kind; distinguishes schema aggregates and Knowledge elements. */
  kind: ObjectKind;
  /** Canonical public Object identity. Do not treat a mutable title or business key as identity. */
  ref: string;
}
```

## Related types

- `sdk/types/ObjectKind.md`
