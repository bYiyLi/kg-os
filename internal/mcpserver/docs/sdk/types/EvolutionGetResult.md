# EvolutionGetResult

Immutable Commit metadata plus KG OS consistency and mutable State Data.

```ts
export interface EvolutionGetResult extends StateSummary {
  /** Whether this State can be interpreted through KG OS high-level models. */
  consistency: ConsistencyStatus;
  /** Whether mutable State Data is present. */
  hasData: boolean;
  /** JSON-compatible mutable State Data; not part of the versioned graph snapshot. */
  data: JsonValue;
}
```

## Related types

- `sdk/types/ConsistencyStatus.md`
- `sdk/types/JsonValue.md`
- `sdk/types/StateSummary.md`
