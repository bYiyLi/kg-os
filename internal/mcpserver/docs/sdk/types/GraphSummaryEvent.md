# GraphSummaryEvent

Successful final Graph streaming event; a missing summary means success is not confirmed.

```ts
export interface GraphSummaryEvent {
  /** Variant tag; Graph streaming events are columns, row or summary. */
  type: "summary";
  /** Resolved Commit in the successful terminal Graph stream summary. */
  state: ResolvedState;
  /** Counters returned by the Lithograph execution; not proof of one new Commit. */
  counters?: JsonValue;
}
```

## Related types

- `sdk/types/JsonValue.md`
- `sdk/types/ResolvedState.md`
