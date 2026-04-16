# Contract: Broker Configuration Extension

## Extended ProviderConfig

```go
// cmd/secret-broker/config.go — EXTENDED
type ProviderConfig struct {
    Type              string        `mapstructure:"type"`
    BaseDir           string        `mapstructure:"base_dir"`
    EncryptionKeyFile string        `mapstructure:"encryption_key_file"`
    OpenBao           OpenBaoConfig `mapstructure:"openbao"`
}
```

The `OpenBaoConfig` sub-struct is only used when `type: "openbao"`.

## YAML Configuration Example

```yaml
provider:
  type: "openbao"
  openbao:
    address: "https://openbao.example.com:8200"
    kv_mount: "secret"
    kv_version: 2
    path_prefix: "agentkeeper"
    timeout: "10s"

    auth:
      method: "jwt"
      mount_path: "jwt"
      jwt:
        signing_key_file: "/etc/agentkeeper/keys/jwt-signing.pem"
        algorithm: "RS256"
        issuer: "agentkeeper-broker"
        subject: "secret-broker-prod"
        audience: "openbao"
        ttl: "5m"
        role: "broker"

    tls:
      ca_cert_file: "/etc/agentkeeper/tls/ca.crt"
      client_cert_file: ""
      client_key_file: ""
      skip_verify: false
```

## Provider Initialization in main.go

```go
// cmd/secret-broker/main.go — EXTENDED provider switch
switch cfg.Provider.Type {
case "file":
    // existing file provider initialization
case "openbao":
    provider, err = openbao.NewProvider(cfg.Provider.OpenBao, openbao.Options{...})
    if err != nil { ... }
    // type-assert io.Closer for shutdown
default:
    return fmt.Errorf("unsupported provider type: %q", cfg.Provider.Type)
}
```

## Viper Defaults for OpenBao

```go
v.SetDefault("provider.openbao.address", "http://127.0.0.1:8200")
v.SetDefault("provider.openbao.kv_mount", "secret")
v.SetDefault("provider.openbao.kv_version", 2)
v.SetDefault("provider.openbao.path_prefix", "")
v.SetDefault("provider.openbao.timeout", "10s")
v.SetDefault("provider.openbao.auth.method", "")
v.SetDefault("provider.openbao.auth.mount_path", "")
v.SetDefault("provider.openbao.auth.jwt.algorithm", "RS256")
v.SetDefault("provider.openbao.auth.jwt.issuer", "agentkeeper-broker")
v.SetDefault("provider.openbao.auth.jwt.subject", "secret-broker")
v.SetDefault("provider.openbao.auth.jwt.audience", "openbao")
v.SetDefault("provider.openbao.auth.jwt.ttl", "5m")
v.SetDefault("provider.openbao.auth.jwt.role", "broker")
v.SetDefault("provider.openbao.tls.skip_verify", false)
```
