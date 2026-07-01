# Contract: Reusable UI Patterns (Typed-Confirmation + One-Time Secret)

**Feature**: `026-users-tab` | **Location**: `web/dashboard/src/components/` (shared across the dashboard — spec: reused by Sessions #35 / Audit #36)

The spec designates the Users tab as the **home** of two dashboard-wide interaction patterns. They are delivered as shared, self-contained Mantine components with strict, testable gate semantics. A third lighter `ConfirmDialog` covers plain confirmations.

---

## A. `TypedConfirmationDialog` (FR-017 / FR-018 / FR-019 · AC-14 · SC-005)

Gates an irreversible action behind typing an exact string.

```text
TypedConfirmationDialog(props: {
  opened: boolean
  title: string
  expected: string                 // fixed word (revoke-all) OR client.displayName (delete)
  prompt: string                   // e.g. "Type the client's name to confirm deletion"
  confirmLabel: string             // e.g. "Delete client"
  destructive?: boolean            // red confirm button (default true)
  onConfirm: () => void | Promise<void>
  onClose: () => void
})
```

**Behavior / rules**:
- The confirm button is **disabled** until `typed === expected` using strict equality — **no `.trim()`, no case-folding**. Trailing whitespace or wrong case keep it disabled (spec edge case; SC-005).
- `Escape`/backdrop close the dialog (they do not confirm) and reset the typed value.
- While `onConfirm` is in flight, the confirm button shows a loading state and is not re-triggerable.

**Acceptance**:
- **AC-TC1** (SC-005): confirm is impossible unless the exact string is typed, in 100% of attempts.
- **AC-TC2**: mismatch (incl. trailing space / wrong case) leaves confirm disabled.
- **AC-TC3**: closing without confirming performs no action and clears input.

**Test contract** (`tests/components/typed-confirmation.test.tsx`):
- Render with `expected='REVOKE'`: type `revoke` → disabled; `REVOKE ` (trailing space) → disabled; `REVOKE` → enabled → click → `onConfirm` called once.
- Render with `expected='acme corp'`: exact display-name match enables; near-miss disables.

---

## B. `OneTimeSecretDialog` (FR-011 / FR-012 / FR-013 / FR-015 · AC-06 / AC-08 · SC-003 / SC-004)

Shows freshly minted secret material **exactly once**, then makes it unrecoverable.

```text
OneTimeSecretDialog(props: {
  opened: boolean
  kind: 'apiKey' | 'credential'
  secret: string                   // the raw value — supplied by the caller from the create response
  meta?: { keyPrefix?: string; expiresAt?: string | null }   // non-secret context to show
  onDone: () => void               // caller clears its secret state here (unmount → unrecoverable)
})
```

**Behavior / rules**:
- The `secret` is rendered in a **high-contrast** block with a copy button; it is displayed **only** here.
- A Checkbox "I have saved this key/secret" gates the **Done** button — Done is **disabled** until checked (FR-012, SC-004).
- Dismissal is blocked until acknowledged: `Escape`/backdrop do **not** close while unacknowledged; `withCloseButton={false}` and `closeOnEscape/closeOnClickOutside={false}` until the box is checked.
- On **Done**, the caller (owning section) sets its `secret` state to `null` so the dialog unmounts and the value is gone — not retrievable from the list, a refresh, the SWR cache, `localStorage`, or `console` (FR-013/FR-023, SC-003).
- The component holds **no** internal persistence and writes nothing to storage/logs.

**Acceptance**:
- **AC-OS1** (SC-003): the raw value appears exactly once; after Done it is unrecoverable from any surface.
- **AC-OS2** (SC-004): Done is disabled until the acknowledgment checkbox is checked, in 100% of attempts.
- **AC-OS3**: interrupting (unmount/reload) loses the secret permanently (edge case "secret dialog interrupted").

**Test contract** (`tests/components/one-time-secret.test.tsx`):
- Render with a secret → assert it is visible once; Done disabled; check the box → Done enabled → click → `onDone` called and (via the owning-section test) the secret is cleared and absent from any subsequent render/cache/log.
- Assert the copy button copies the raw value (mock clipboard) but nothing is logged.

---

## C. `ConfirmDialog` (FR-024 — plain confirmations)

For destructive actions that require **a** confirmation but not a typed string: revoke role, revoke path-rule, revoke API key.

```text
ConfirmDialog(props: { opened, title, message, confirmLabel, destructive?, onConfirm, onClose })
```

- Confirm is always enabled (no typed gate); `onConfirm` runs the action, then the caller notifies + revalidates.
- Used where the spec requires confirmation but not the typed pattern (US5 revokes, US4 key revoke).

**Test contract** (`tests/components/confirm-dialog.test.tsx`): confirm triggers `onConfirm` once; close triggers `onClose` and no action.

---

## D. `CopyableId` (FR-004 · R10)

```text
CopyableId(props: { value: string; truncate?: boolean })
```

- `truncate` (list rows) shows a shortened id; detail header shows the full id; **both** copy the **full** `value` via `@mantine/hooks` `useClipboard` with a brief "copied" confirmation.

**Test contract** (`tests/components/copyable-id.test.tsx`): click copy → clipboard receives the full value → brief confirmation shown.

---

## E. Retry Affordance (FR-022 · SC-008 — shared error+retry UI contract)

Every list, detail, and sub-section that reads via `useValidatedSWR` renders one of three states: loading, data (or its own empty state), or **error**. The error state MUST render a visible **Retry** control that, when activated, re-issues the exact same failed request — not a full page reload and not a reset of filters/pagination. This is a **contract**, not a new shared component: each read surface wires its own SWR error branch to a `Retry` button that calls that hook's own `mutate()` (list: `useClients`; detail: `useClientDetail`; role catalog: `useRoles`), so retry always hits the identical URL/params that failed.

**Acceptance**:
- **AC-RT1** (SC-008): a failed read shows an explicit error state (never a blank or silent failure) with a Retry control.
- **AC-RT2**: activating Retry re-issues the identical request rather than navigating away or resetting filters/pagination/cursor state.

**Test contract**: covered inline within each read surface's own integration test rather than a separate component test (there is no standalone `RetryableError` component) — see `tests/features/users/list.test.tsx`, `detail.test.tsx`, `roles-pathrules.test.tsx`, and `sessions.test.tsx` (tasks.md T006/T020/T036/T043), each of which stubs a failed fetch and asserts a Retry control that re-triggers the same request.
