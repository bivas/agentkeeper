# Contract: Validated Mutation Boundary (`apiMutate`)

**Feature**: `027-sessions-tab` — FR-011, FR-012, FR-013, FR-019 · US3, US8 · SC-003, SC-004

The scaffold's `src/lib/api/fetcher.ts` is **read-only** (GET + Zod parse). Both
revoke actions need a validated write plus revalidation. This adds **one** narrow,
shared transport seam at `src/lib/api/mutation.ts` (constitution III/IV; Research
R5). It is the only new abstraction beyond the scaffold's three seams and is
reusable by sibling Wave-3 tabs.

## Signature

```text
apiMutate<T>(
  url: string,
  init: { method: 'POST' | 'DELETE'; body?: unknown },
  schema?: ZodType<T>,
): Promise<T | void>
```

## Behavior

1. `fetch(url, { method, headers: body ? { 'Content-Type': 'application/json' } : undefined, body: body ? JSON.stringify(body) : undefined })`. **No** identity headers are added — operator attribution is done downstream by the BFF from forwarded headers.
2. **Non-2xx** → read the JSON body and try to parse the platform envelope `ErrorEnvelope = { error, message, details? }`:
   - valid envelope → throw a typed `ApiError` carrying `status`, `error`, `message`, `details`.
   - not an envelope / unparseable → throw the scaffold's `HttpError(status, url)`.
3. **2xx** → if a `schema` is given, `schema.parse(json)` and return `T` (a validation failure reuses the scaffold's notify+log path and throws `ValidationError`); if no `schema`, resolve `void`.

`ApiError` is added to `src/lib/api/errors.ts` alongside `ValidationError`/`HttpError` (`name: 'ApiError'`, fields `status`, `code`, `message`, `details?`). `ErrorEnvelopeSchema` (data-model.md §6) is also defined in `src/lib/api/errors.ts` — a platform shape, not a feature one — and re-exported from `features/sessions/api/schemas.ts` for feature-internal convenience.

## Revalidation + notification contract (feature hook `useRevoke`)

- On **success**: raise a Mantine success notification (revoke-one: generic success; revoke-all: **"Revoked N sessions"** from `revokedCount`, FR-013), then call SWR **`mutate()`** on the affected read key(s) — the grouped read and any open `useClientSessions` key — so the view revalidates to the real backend state without a manual reload (FR-019 / SC-004).
- On **failure**: raise a Mantine failure notification using the `ApiError.message` (meaningful message, FR-019), and **do not** apply any optimistic/"revoked" state — the view stays truthful and revalidates (FR-019, edge case "revoke of an already-ended session").
- No optimistic UI for destructive actions (Research R5): the source of truth is always the re-fetch.

## Acceptance

- **AC-MUT1** (US3-AS1 / FR-011): `DELETE /api/sessions/{id}` on 200 → success notification + revalidation; the revoked session leaves the active view on refresh.
- **AC-MUT2** (US3-AS3 / FR-013): `POST …/sessions/revoke-all` on 200 → "Revoked N sessions" (N = `revokedCount`, including 0) + revalidation.
- **AC-MUT3** (US3-AS4 / US8 / FR-019 / SC-004): a backend-rejected revoke → failure notification with the envelope message and **no** stale "revoked" state; the affected view revalidates.

## Test contract (`tests/features/sessions/revoke.test.tsx`, US3/US8)

- Stub `fetch` for `DELETE`/`POST` returning 200 → assert `apiMutate` resolves the parsed result, `notifications.show` called (success; revoke-all message includes the count), and `mutate` invoked for the read key.
- Stub a non-2xx envelope → assert `apiMutate` rejects with `ApiError` carrying `message`, a failure notification fires, and no success/"revoked" state is presented.
- Stub a non-envelope non-2xx → assert `HttpError` fallback.
