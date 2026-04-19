// Package openbao provides the OpenBao-backed implementation of the
// secret.Provider interface used by the secret-broker binary.
//
// # OTel metrics
//
// The package emits the following OpenTelemetry instruments via the
// shared meter provider. Names are stable and part of the operational
// contract with downstream dashboards/alerts.
//
//   - openbao_get_total            — count of secret Get operations
//   - openbao_get_duration_seconds — histogram of Get latency
//   - openbao_auth_total           — count of authentication attempts
//   - openbao_health_check_total   — count of HealthWithContext calls
//   - openbao_token_renewal_total  — count of watcher-driven renewal events
//   - openbao_degraded_transitions_total — count of degraded/recovered transitions
//
// # openbao_token_renewal_errors_total (FR-041)
//
// Unit: "{error}". Description: "Count of OpenBao token renewal/
// re-auth errors, partitioned by reason."
//
// The counter is incremented exclusively from
// `token_lifecycle.go:retryReauth` — never from Login, Renew, or
// HealthWithContext. Successful renewal/re-auth paths do NOT touch
// the counter (zero-spam guarantee enforced by
// TestRetryReauth_Success_NoErrorCounter).
//
// The `reason` attribute MUST be one of the following six canonical
// buckets; any free-form string is a plan-drift and will fail review:
//
//   - "renew_self_failed"   — client.Auth().Token().RenewSelf(...) returned
//     an error before falling through to re-auth.
//   - "reauth_login_failed" — fallback authMethod.Login(...) returned an
//     error (network, denied, file not readable, JWT sign failure, ...).
//   - "empty_client_token"  — Login returned a *api.Secret whose
//     ClientToken was empty (or a nil Auth envelope yielding no usable
//     token).
//   - "lookup_self_failed"  — tokenAuth.Login lookup-self validation
//     failed (errLookupSelfEmpty / errLookupSelfTokenMismatch /
//     errLookupSelfMissingAccessor in the error chain).
//   - "context_cancelled"   — parent context cancelled while the retry
//     loop was in flight. Recorded at most once per cancel, never per
//     retry attempt.
//   - "backoff_exhausted"   — exponential-backoff loop exhausted all
//     configured attempts without a successful renewal/re-auth.
//     Recorded once at the final give-up point.
//
// A single retry attempt that fails both RenewSelf and Login emits two
// distinct increments with two distinct reasons — one
// "renew_self_failed" and one "reauth_login_failed" — never a single
// generic one. See plan.md §Per-FR Decisions — FR-041 for the full
// contract.
package openbao
