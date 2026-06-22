# Contract: Validated Data-Fetch Boundary (SWR + Zod)

**Feature**: 020-frontend-scaffold — FR-005, FR-006, FR-007 · US2 · SC-003

The single transport boundary every tab reuses. Lives in `src/lib/api/`. Components MUST consume data only through this boundary; they MUST NOT call `fetch` or validate responses themselves (constitution Principle III).

## Global SWR configuration

A `<SWRConfig>` at the app root MUST set:

| Option | Value | Requirement |
|---|---|---|
| `revalidateOnFocus` | `true` | FR-007 — revalidate when the window regains focus |
| `revalidateOnReconnect` | `true` | FR-007 — revalidate on network reconnect |

## `fetcher(url, schema)`

```text
fetcher<T>(url: string, schema: ZodType<T>): Promise<T>
```

Behavior:
1. `fetch(url)` (same-origin; `url` is under the `/api` base — see `runtime.ts`).
2. Non-2xx → throw an `HttpError` (status + url) so SWR exposes `error`.
3. Parse body as JSON, then `schema.parse(json)`.
4. On `ZodError`:
   - Raise a **Mantine notification** (user-visible) — FR-006.
   - `console.error` the **raw payload** + Zod issues — FR-006 (logged for diagnosis).
   - Throw a typed `ValidationError` (see `data-model.md` §3) so SWR populates `error` and the component receives **no** data — FR-006 (never pass unvalidated data).
5. On success → return the parsed, typed value `T`.

## `useValidatedSWR(key, schema, options?)`

```text
useValidatedSWR<T>(
  key: string | null,
  schema: ZodType<T>,
  options?: { refreshInterval?: number } & SWRConfiguration
): { data?: T; error?: Error; isLoading: boolean; mutate: KeyedMutator<T> }
```

- Wraps `useSWR(key, (url) => fetcher(url, schema), options)`.
- Exposes a per-call **`refreshInterval`** seam (ms) for live data (Sessions/Audit) — FR-007. Default: no polling.
- `key === null` disables the request (conditional fetching).

## Acceptance

- **AC-FB1** (US2 AC#1 / SC-003): A response matching the schema → the validated, typed data is returned to the component; `error` is undefined.
- **AC-FB2** (US2 AC#2 / FR-006): A response violating the schema → a notification is shown, the raw payload is logged, `data` is `undefined`, and `error` is a `ValidationError`. **100% of validation failures surface** (SC-003).
- **AC-FB3** (US2 AC#3 / FR-007): Window focus and reconnect trigger revalidation; a view can opt into `refreshInterval` polling.

## Test contract (`tests/lib/fetcher.test.ts`, US2)

- Stub `fetch` to return a valid payload → assert parsed data returned.
- Stub `fetch` to return an invalid payload → assert (a) Mantine notification invoked, (b) `console.error` called with the raw payload, (c) the promise rejects with `ValidationError` / SWR `error` set and no `data`.
- Assert the hook forwards `refreshInterval` to SWR.
