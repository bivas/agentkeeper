# Contract: AuthMethod Interface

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
    mountPath string // default: "jwt"
    role      string // OpenBao JWT auth role name
}

func (a *jwtAuth) Login(ctx context.Context, client *api.Client) (*api.Secret, error)
func (a *jwtAuth) Name() string // returns "jwt"
```

**Login flow**:
1. Call `issuer.Issue()` to sign a new JWT
2. POST to `/auth/{mountPath}/login` with `{"jwt": signedToken, "role": role}`
3. Return the auth secret (contains ClientToken, LeaseDuration, Renewable)

## AppRole Auth Implementation

```go
type appRoleAuth struct {
    roleIDFile   string
    secretIDFile string
    mountPath    string // default: "approle"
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
