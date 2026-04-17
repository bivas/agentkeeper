# Contract: AuthMethod Interface

> **Reshaped under AGE-341 / Closure / FR-090.** Each auth method owns
> its own `mount_path` (previously a shared `auth.mount_path` key that
> collapsed AppRole and JWT onto the same mount). The JWT issuer no
> longer takes a `subject` — `sub` is derived at issue time from
> `issuer` and the configured role name. `audience` is a **required**
> JWT field; `role` is **optional with a Viper default of `"broker"`**
> (per R5.2 PO-fidelity fix on AGE-343, 2026-04-17). These are the only
> two PRD additions this closure permits.

Internal interface within `pkg/openbao/` for authentication strategy abstraction.

```go
// pkg/openbao/auth.go
type AuthMethod interface {
    // Login authenticates to OpenBao and returns the auth secret containing
    // the client token. The caller sets the token on the client.
    Login(ctx context.Context, client *api.Client) (*api.Secret, error)

    // Name returns the auth method identifier for logging and metrics.
    Name() string
}
```

## JWT Auth Implementation

```go
type jwtAuth struct {
    issuer    *jwtissuer.Issuer
    mountPath string // sourced from cfg.Auth.JWT.MountPath; default "jwt"
    role      string // OpenBao JWT auth role name; OPTIONAL, Viper default "broker" (FR-090 PRD addition; R5.2 PO-fidelity fix)
}

func (a *jwtAuth) Login(ctx context.Context, client *api.Client) (*api.Secret, error)
func (a *jwtAuth) Name() string // returns "jwt"
```

**Login flow**:
1. Call `issuer.Issue()` to sign a new JWT. Claims:
   - `iss` — from `cfg.Auth.JWT.Issuer` (default `"agentkeeper-broker"`)
   - `aud` — from `cfg.Auth.JWT.Audience` (required; PRD addition
     FR-090)
   - `sub` — **derived** at issue time as `"<issuer>/<role>"` (for the
     defaults above: `"agentkeeper-broker/broker"`). This eliminates
     the pre-closure foot-gun where operators could set a `subject`
     that did not match the OpenBao role's `bound_subject` and get a
     confusing 400 at login time.
   - `iat` / `nbf` / `exp` — standard time claims; TTL from
     `cfg.Auth.JWT.TTL`.
2. POST to `/auth/{mountPath}/login` with `{"jwt": signedToken, "role": role}`.
3. Return the auth secret (contains `ClientToken`, `LeaseDuration`,
   `Renewable`).

**Error cases**: Missing `auth.jwt.audience`, missing
`auth.jwt.key_file`, signer load failure, OpenBao 400 (mismatched
`bound_audiences` / `bound_subject` / role). Note: **missing
`auth.jwt.role` is NOT an error** — Viper defaults it to `"broker"`
(R5.2 PO-fidelity fix, 2026-04-17). Operators get a validation error
only if they explicitly set `role: ""` (empty override).

## AppRole Auth Implementation

```go
type appRoleAuth struct {
    roleIDFile   string
    secretIDFile string
    mountPath    string // sourced from cfg.Auth.AppRole.MountPath; default "approle"
}

func (a *appRoleAuth) Login(ctx context.Context, client *api.Client) (*api.Secret, error)
func (a *appRoleAuth) Name() string // returns "approle"
```

**Login flow**:
1. Read role-id from `roleIDFile` (trim whitespace)
2. Read secret-id from `secretIDFile` (trim whitespace)
3. POST to `/auth/{mountPath}/login` with `{"role_id": roleID, "secret_id": secretID}`
4. Return the auth secret

**Error cases**: File not found, empty file, OpenBao rejection.

## Token Auth Implementation

```go
type tokenAuth struct {
    tokenFile string
    // Token auth is mount-less — no `mount_path` field.
}

func (a *tokenAuth) Login(ctx context.Context, client *api.Client) (*api.Secret, error)
func (a *tokenAuth) Name() string // returns "token"
```

**Login flow**:
1. Read token from `tokenFile` (trim whitespace)
2. Call `auth/token/lookup-self` to validate the token
3. Return a synthetic `*api.Secret` with the token and its TTL

**Note**: Static tokens do not go through a login endpoint — the token is used
directly. The `Login` call validates the token is usable and returns its metadata
for the lifecycle manager to track TTL.

## Per-Method Mount-Path Resolution (FR-090)

Each method picks up its mount path from its own config block, so an
operator running both JWT and AppRole side-by-side (e.g. during
migration) can put them on non-default mounts without collision:

| Method | Config field | Default |
|--------|--------------|---------|
| JWT | `provider.openbao.auth.jwt.mount_path` | `"jwt"` |
| AppRole | `provider.openbao.auth.approle.mount_path` | `"approle"` |
| Token | *(none — mount-less)* | — |

`pkg/openbao/auth.go` MUST NOT read a shared `auth.mount_path` field;
the pre-closure shared key has been removed from `OpenBaoConfig`
entirely (see `contracts/broker-config.md` for the migration table).
