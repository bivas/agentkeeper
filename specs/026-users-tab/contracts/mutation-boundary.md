# Contract: Mutation Boundary (`apiMutate` + `runMutation`)

**Feature**: `026-users-tab` | **Location**: `web/dashboard/src/lib/api/mutate.ts`

The single **write** transport seam, sitting beside the scaffold's GET-only `fetcher`/`useValidatedSWR` (`020-frontend-scaffold`, `src/lib/api/`). Components MUST perform mutations only through this boundary (constitution Principle III) — never by calling `fetch` directly.

---

## `apiMutate(url, options)`

```text
apiMutate<T = void>(
  url: string,
  options: {
    method: 'POST' | 'DELETE'
    body?: unknown                  // JSON-serialized when present
    schema?: ZodType<T>             // when set, the 2xx body is parsed & returned as T
    sensitive?: boolean             // when true, NEVER log the raw payload (secret-bearing responses)
  }
): Promise<T>
```

**Behavior**:
1. `fetch(url, { method, headers, body })` — `Content-Type: application/json` and `JSON.stringify(body)` only when `body` is present.
2. **Non-2xx** → read the body, `ErrorEnvelope.safeParse` it; throw an `HttpError(status, url, message, code)` where `message`/`code` come from the envelope (or a generic fallback if unparseable). This gives `runMutation` a meaningful, non-secret failure string (FR-020).
3. **`204`** (or no `schema`) → resolve `undefined` (`void`).
4. **2xx with `schema`** → `schema.safeParse(body)`; on success return the typed value; on failure throw a `ValidationError`.
5. **Logging rule (security-critical)**: when `sensitive !== true`, a validation failure may `console.error` the raw payload + issues (parity with the GET `fetcher`). When **`sensitive === true`**, it MUST NOT log the raw payload, the parsed value, or issues that could contain the secret — it logs only a redacted message (FR-013/FR-015/FR-023, SC-003/SC-007). The two secret-bearing creates (`ApiKeyCreated`, `CredentialCreated`) MUST be called with `sensitive: true`.

**`HttpError`** is extended (from the scaffold's `errors.ts`) to optionally carry `code` (envelope `error`) and a human `message`; existing GET-path usage is unaffected (new fields optional).

---

## `runMutation(config)` — notify + revalidate convention (FR-020/021/022 · SC-006)

```text
runMutation<T>(config: {
  action: string                         // e.g. 'register client', 'revoke all sessions'
  run: () => Promise<T>                  // usually () => apiMutate(...)
  revalidate?: () => Promise<unknown>    // SWR mutate() for the affected key
  successMessage?: string | ((r: T) => string)
  onSuccess?: (r: T) => void             // e.g. navigate, open one-time dialog, close form
}): Promise<{ ok: true; result: T } | { ok: false; error: unknown }>
```

**Behavior**:
- `await run()`. On success: show a **green** notification (`successMessage`), `await revalidate?.()`, then `onSuccess?(result)`; return `{ ok: true, result }`.
- On throw: show a **red** notification with `HttpError.message` (envelope text) or a generic `"Failed to {action}"`; do **not** apply any optimistic/stale success state; return `{ ok: false, error }`.
- Guarantees the FR-020 (always notify) + FR-021 (always revalidate) + SC-006 (100%) invariant in one place.

---

## Acceptance

- **AC-MB1** (FR-020): every mutation path yields exactly one success or one failure notification.
- **AC-MB2** (FR-021/SC-006): on success the affected SWR key is revalidated (detail after per-client actions; list after delete/register).
- **AC-MB3** (FR-023/SC-003/SC-007): with `sensitive: true`, no raw `key`/`secret` is written to `console`, the SWR cache, or `localStorage`, even on a validation failure.
- **AC-MB4** (FR-020): a non-2xx surfaces the BFF envelope `message` (not a bare status) in the failure notification.

## Test contract (`tests/lib/api/mutate.test.ts`)

- POST with `schema` → returns parsed typed value; DELETE `204` → resolves void.
- Non-2xx with `{ error, message }` body → rejects with `HttpError` carrying that `message`/`code`.
- Non-2xx with unparseable body → rejects with a generic message (no throw-in-throw).
- `sensitive: true` + a response that fails the schema → assert `console.error` is **not** called with the raw payload (spy asserts no secret leak); `sensitive` unset → parity logging allowed.
- `runMutation` success → notification shown + `revalidate` called + `onSuccess` called; failure → red notification with envelope message + no `revalidate`/optimistic state.
