# StateCreateRequest

Create a Commit, even with no graph delta, on an existing Branch.

```ts
export interface StateCreateRequest {
  /** Existing target Branch name; a plain Branch name, not branch/<name>. */
  branch: string;
  /** Optional mutable JSON State Data to accompany the newly created Commit. */
  data?: JsonValue;
  /** Optional author text preserved as Commit metadata when a Commit is created. */
  author?: string;
  /** Optional Commit message: describe the post-change world and actual delta per guides/evolution.md; not every operation creates a Commit. */
  message?: string;
}
```

## Related types

- `sdk/types/JsonValue.md`
