# Contract: Feature Components (Users Tab Presentational Surfaces)

**Feature**: `026-users-tab` | **Location**: `web/dashboard/src/features/users/` (`.tsx` + `components/`)

The four shared cross-dashboard patterns (`TypedConfirmationDialog`, `OneTimeSecretDialog`, `ConfirmDialog`, `CopyableId`) have full behavioral contracts in [ui-patterns.md](./ui-patterns.md). This contract covers the **ten Users-tab-local presentational components** — routes and sub-section components that consume the shared patterns and the `features/users/api.ts` read/write functions ([bff-consumption.md](./bff-consumption.md), [mutation-boundary.md](./mutation-boundary.md)) but are not themselves reused elsewhere. Each row gives a **one-line props-in / callbacks-out signature**; full behavior for each is already specified by its owning task in `tasks.md` and the data shapes in `data-model.md`.

| Component | File | Props (in) | Callbacks (out) |
|---|---|---|---|
| `ClientTable` | `features/users/components/ClientTable.tsx` | `{ clients: ClientSummary[]; loading: boolean; error?: unknown; sort: SortState \| null; hasNext: boolean; hasPrev: boolean }` | `onRowActivate(id): void`, `onSortChange(sort): void`, `onNextPage(): void`, `onPrevPage(): void`, `onRetry(): void` |
| `UsersListRoute` | `features/users/UsersListRoute.tsx` | none (top-level route; reads filters from the URL via `useFilterState`) | none (owns navigation internally via `navigate('/users/{id}')`) |
| `RegisterClientDialog` | `features/users/components/RegisterClientDialog.tsx` | `{ opened: boolean }` | `onClose(): void` (cancel/dismiss); on success, navigates internally via `runMutation`'s `onSuccess` |
| `OverviewSection` | `features/users/components/OverviewSection.tsx` | `{ client: ClientCore }` (read-only) | none |
| `ClientDetailRoute` | `features/users/ClientDetailRoute.tsx` | none (top-level route; reads `:clientId` from the router) | none (owns the Delete action and sub-section wiring internally) |
| `ApiKeysSection` | `features/users/components/ApiKeysSection.tsx` | `{ clientId: string; apiKeys: ApiKeySummary[] }` | `onMutated(): Promise<unknown>` (the T022 detail `mutate`, passed down for `runMutation` to revalidate after create/revoke) |
| `CredentialsSection` | `features/users/components/CredentialsSection.tsx` | `{ clientId: string }` (no list — one-time reveal only, FR-015) | `onMutated(): Promise<unknown>` (detail `mutate`, revalidated after create) |
| `RolesSection` | `features/users/components/RolesSection.tsx` | `{ clientId: string; roles: RoleRef[] }` | `onMutated(): Promise<unknown>` (detail `mutate`, revalidated after assign/revoke) |
| `PathRulesSection` | `features/users/components/PathRulesSection.tsx` | `{ clientId: string; pathRules: PathRule[] }` | `onMutated(): Promise<unknown>` (detail `mutate`, revalidated after grant/revoke) |
| `SessionsSection` | `features/users/components/SessionsSection.tsx` | `{ clientId: string; activeSessionCount: number; activeSessionCountCapped: boolean }` | `onMutated(): Promise<unknown>` (detail `mutate`, revalidated after revoke-all) |

**Conventions common to all ten**:
- None of these components call `fetch`/`apiMutate` directly with ad-hoc handling — all mutations go through `runMutation` (Principle III; [mutation-boundary.md](./mutation-boundary.md)), and every read comes from a typed hook in `features/users/api.ts`, never a prop-drilled raw fetch.
- The five detail sub-section components (`ApiKeysSection`, `CredentialsSection`, `RolesSection`, `PathRulesSection`, `SessionsSection`) each receive their slice of `ClientDetail` as props from `ClientDetailRoute` (already fetched by the T022 `useClientDetail` hook) rather than re-fetching, and each is handed that same hook's `mutate` (named `onMutated` above) as the `revalidate` callback for its own `runMutation` calls.
- `ClientTable`'s `onRetry` and any sub-section's implicit retry path follow the shared [Retry Affordance contract](./ui-patterns.md#e-retry-affordance-fr-022--sc-008--shared-errorretry-ui-contract) (§E).
