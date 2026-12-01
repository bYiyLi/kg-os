# JsonObject

JSON-compatible map with string keys and recursively valid values.

```ts
export interface JsonObject {
  /** Any string-keyed property with a recursively JSON-compatible value. */
  [key: string]: JsonValue;
}
```

## Related types

- `sdk/types/JsonValue.md`
