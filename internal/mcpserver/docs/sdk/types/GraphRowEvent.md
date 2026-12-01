# GraphRowEvent

One streamed row of values corresponding to columns.

```ts
export interface GraphRowEvent {
  /** Variant tag; Graph streaming events are columns, row or summary. */
  type: "row";
  /** One row of JSON-compatible Cypher values in column order. */
  row: JsonValue[];
}
```

## Related types

- `sdk/types/JsonValue.md`
