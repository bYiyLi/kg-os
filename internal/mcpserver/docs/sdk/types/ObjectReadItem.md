# ObjectReadItem

One requested Object with its public logical JSON value.

```ts
export interface ObjectReadItem {
  /** Public KG OS Object kind; distinguishes schema aggregates and Knowledge elements. */
  kind: ObjectKind;
  /** Canonical public Object identity. Do not treat a mutable title or business key as identity. */
  ref: string;
  /** Public JSON representation of the requested Ontology or Knowledge Object. */
  value: JsonValue;
}
```

## Related types

- `sdk/types/JsonValue.md`
- `sdk/types/ObjectKind.md`
