// Package auditorcontainer provides a Testcontainers helper for bringing
// up the central client-auditor service from Go tests. The helper is
// modelled on internal/testutil/pgcontainer/pgcontainer.go and ships in
// 010-kind-up-dev / Phase 4 / T061 to support the US-2 system test
// (tests/system/us2_audit_http_sink_test.go) and any future system test
// that needs a live auditor reachable from the host.
//
// Container shape:
//
//   - Image:        client-auditor:latest (built locally via
//     `make docker-build-auditor`).
//   - Exposed port: 8088/tcp (the auditor's default HTTP listener — see
//     internal/auditor/config setDefaults).
//   - JSONL output: an in-container directory at
//     /var/lib/agentkeeper/audit. Tests read the persisted
//     JSONL events via [AuditorContainer.JSONLContents]
//     (which streams `cat /var/lib/agentkeeper/audit/*.jsonl`
//     inside the container) so the helper does not need to
//     bind-mount a host directory and therefore stays
//     portable across Docker-Desktop / colima / podman.
//
// Behaviour when client-auditor:latest is not present locally: Start
// returns a wrapped error naming the missing image so the caller can
// either (a) skip the test via t.Skip with a clear "run
// `make docker-build-auditor` first" hint, or (b) fail hard if the harness
// guarantees the image exists. We deliberately do NOT auto-build from the
// repo Dockerfile here — a 5-minute multi-stage build at test setup is
// not acceptable for a default `make test-system` gate. Pre-building is a
// trivial single-target invocation; system tests document this in their
// header comments.
package auditorcontainer

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

const (
	// AuditorImage is the locally-built image tag the helper expects.
	// Bumping this is a narrow Phase-4 scope decision and lives here so
	// callers can assert against it in error messages.
	AuditorImage = "client-auditor:latest"

	// auditorPort matches `internal/auditor/config.setDefaults` —
	// `server.address: ":8088"`. Bumping the listener default is a
	// breaking change in the contract docs; keep this constant in lock-
	// step with the broker config default.
	auditorPort = "8088/tcp"

	// auditorJSONLDir is the in-container path the client-auditor binary
	// writes its append-only JSONL files to (default
	// `audit.output_dir`). Tests read this directory via
	// [AuditorContainer.JSONLContents] for the SC-003 / FR-063 durability
	// assertion.
	auditorJSONLDir = "/var/lib/agentkeeper/audit"

	// auditorStartupTimeout bounds the combined wait strategy. 60 s
	// accommodates a cold container start + the readiness-probe handshake
	// without making the system suite hang on Docker stalls.
	auditorStartupTimeout = 60 * time.Second

	// auditorReadyLogLine matches the zap "HTTP server listening" line
	// emitted by cmd/client-auditor/main.go run() once the auditor's HTTP
	// listener is bound. We pair it with ForListeningPort so a premature
	// panic before the HTTP listener binds still fails the wait, not just
	// the log emit.
	auditorReadyLogLine = "HTTP server listening"

	// healthzProbeTimeout caps how long Start polls /healthz after the
	// wait strategy reports ready. The auditor performs file-sink init
	// after binding the listener so a short HTTP probe avoids a flaky
	// "connection accepted but request dropped" race.
	healthzProbeTimeout = 15 * time.Second
)

// defaultAuditorConfig is the YAML config materialised into the
// container at /etc/agentkeeper/config.yaml so the binary can load
// without errors. Mirrors the in-process defaults from
// internal/auditor/config.setDefaults; we include them explicitly here
// so a future setDefaults change doesn't silently desync the test
// fixture (the config-vs-default test in internal/auditor/config covers
// the schema invariants).
const defaultAuditorConfig = `audit:
  output_dir: /var/lib/agentkeeper/audit
  max_file_size: 1073741824
  rotate_day_boundary: true
  fsync_per_event: true
  drain_timeout: 30s

server:
  address: ":8088"
  read_timeout: 10s
  write_timeout: 10s
  idle_timeout: 120s
  shutdown_timeout: 30s
  max_batch_size: 1000

log:
  level: info
  encoding: json
  output_paths:
    - stdout
  error_output_paths:
    - stderr
`

// AuditorContainer is the typed handle returned by Start. Callers MUST
// invoke Close (typically via t.Cleanup) — the container is otherwise
// leaked across the test binary's lifetime.
type AuditorContainer struct {
	container testcontainers.Container
	hostPort  string
}

// Start brings up the client-auditor:latest container with the helper's
// pinned wait strategy and returns a handle exposing HostPort + the
// JSONL-reading accessor.
//
// Caller responsibility:
//
//   - Register cleanup via t.Cleanup(func() { _ = c.Close(ctx) }).
//   - Pre-build the image with `make docker-build-auditor` before
//     invoking the system test that imports this package.
//
// Returns an error when the image is missing locally (Docker daemon
// returns "No such image"), when the wait strategy times out, or when the
// host's mapped port can't be resolved — all three surfaces are wrapped
// with enough context to actionably tell the caller which step failed.
func Start(ctx context.Context, t *testing.T) (*AuditorContainer, error) {
	t.Helper()

	req := testcontainers.ContainerRequest{
		Image:        AuditorImage,
		ExposedPorts: []string{auditorPort},
		Files: []testcontainers.ContainerFile{
			{
				// The Dockerfile CMD is `--config
				// /etc/agentkeeper/config.yaml`, but the runtime stage
				// doesn't ship that file. Materialise a minimal config
				// here so the binary loads cleanly with the defaults
				// from internal/auditor/config.setDefaults (server
				// address ":8088", audit dir
				// /var/lib/agentkeeper/audit).
				Reader:            strings.NewReader(defaultAuditorConfig),
				ContainerFilePath: "/etc/agentkeeper/config.yaml",
				FileMode:          0o644,
			},
		},
		WaitingFor: wait.ForAll(
			wait.ForLog(auditorReadyLogLine),
			wait.ForListeningPort(auditorPort),
		).WithDeadline(auditorStartupTimeout),
	}

	c, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: req,
		Started:          true,
	})
	if err != nil {
		if isMissingImageErr(err) {
			return nil, fmt.Errorf("auditorcontainer.Start: image %q not found locally; run `make docker-build-auditor` first: %w", AuditorImage, err)
		}
		return nil, fmt.Errorf("auditorcontainer.Start: starting container: %w", err)
	}

	host, err := c.Host(ctx)
	if err != nil {
		_ = c.Terminate(context.Background())
		return nil, fmt.Errorf("auditorcontainer.Start: resolving host: %w", err)
	}
	mapped, err := c.MappedPort(ctx, auditorPort)
	if err != nil {
		_ = c.Terminate(context.Background())
		return nil, fmt.Errorf("auditorcontainer.Start: resolving mapped port: %w", err)
	}

	hp := fmt.Sprintf("%s:%s", host, mapped.Port())

	if err := waitForReadyz(ctx, hp); err != nil {
		_ = c.Terminate(context.Background())
		return nil, fmt.Errorf("auditorcontainer.Start: readiness probe: %w", err)
	}

	return &AuditorContainer{
		container: c,
		hostPort:  hp,
	}, nil
}

// MustStart is the require.NoError-wrapped version for system tests that
// don't want to handle the error explicitly. Mirrors pgcontainer.Start
// shape (return container + connStr), but the auditor-specific surface
// is structured enough that we keep Start error-returning and provide
// MustStart as a thin wrapper for the common test path.
func MustStart(ctx context.Context, t *testing.T) *AuditorContainer {
	t.Helper()
	c, err := Start(ctx, t)
	require.NoError(t, err, "auditorcontainer.MustStart")
	return c
}

// HostPort returns the "host:port" string the broker / admin / session
// services should plug into their `auditor.base_url` config to reach this
// container's HTTP listener (e.g. `http://<HostPort>` is the BaseURL).
func (c *AuditorContainer) HostPort() string { return c.hostPort }

// JSONLDir returns the in-container path where the auditor's append-only
// JSONL files live. Documentation accessor — tests should call
// [AuditorContainer.JSONLContents] to read the files themselves.
func (c *AuditorContainer) JSONLDir() string { return auditorJSONLDir }

// Container exposes the underlying testcontainers handle for callers that
// need to stop / restart it mid-test (the SC-003 restart-safety assertion
// in tests/system/us2_audit_http_sink_test.go is the prime use case).
func (c *AuditorContainer) Container() testcontainers.Container { return c.container }

// BaseURL is a convenience that returns http://<HostPort>, the canonical
// `auditor.base_url` value the broker / admin / session config block
// expects (audit-http-sink.md §5).
func (c *AuditorContainer) BaseURL() string { return "http://" + c.hostPort }

// JSONLContents streams every persisted .jsonl line from the auditor's
// in-container JSONLDir. Lines are returned newline-separated and
// trimmed; an empty slice means the auditor hasn't persisted any events
// yet. Implemented via `container.Exec` so the helper stays portable
// across Docker-Desktop / colima / podman without requiring a
// HostConfigModifier bind-mount.
func (c *AuditorContainer) JSONLContents(ctx context.Context) ([]string, error) {
	if c == nil || c.container == nil {
		return nil, errors.New("auditorcontainer.JSONLContents: nil container")
	}
	exitCode, reader, err := c.container.Exec(ctx,
		[]string{"sh", "-c", "cat " + auditorJSONLDir + "/audit-*.jsonl 2>/dev/null || true"})
	if err != nil {
		return nil, fmt.Errorf("auditorcontainer.JSONLContents: exec: %w", err)
	}
	if exitCode != 0 && exitCode != 1 { // 1 = no files matched glob; tolerated
		return nil, fmt.Errorf("auditorcontainer.JSONLContents: exec exited %d", exitCode)
	}
	buf, err := io.ReadAll(reader)
	if err != nil {
		return nil, fmt.Errorf("auditorcontainer.JSONLContents: reading exec stdout: %w", err)
	}
	// testcontainers-go Exec returns a multiplexed stream; strip the 8-byte
	// Docker stream header from each frame defensively. When the stream
	// is single-channel (no header) the trim is a no-op because the
	// header marker (0x01 / 0x02) wouldn't appear at the start of valid
	// audit JSON ("{" = 0x7B).
	cleaned := stripDockerStreamHeader(buf)
	cleaned = bytes.TrimSpace(cleaned)
	if len(cleaned) == 0 {
		return nil, nil
	}
	return strings.Split(string(cleaned), "\n"), nil
}

// Close terminates the container with a bounded timeout. Idempotent: a
// nil receiver is a no-op so deferred Cleanup paths can call this even
// when Start failed mid-construction.
func (c *AuditorContainer) Close(ctx context.Context) error {
	if c == nil || c.container == nil {
		return nil
	}
	cancelCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return c.container.Terminate(cancelCtx)
}

// waitForReadyz polls the auditor's HTTP listener with short backoff
// until it returns a 200 on /healthz, or until ctx cancels. The wait
// strategy already gates on the listening port + log line, but the
// auditor performs file-sink initialisation after binding the listener,
// so we add a short HTTP probe to ensure /healthz is OK before handing
// control back to the test.
func waitForReadyz(ctx context.Context, hostPort string) error {
	probeCtx, cancel := context.WithTimeout(ctx, healthzProbeTimeout)
	defer cancel()

	url := "http://" + hostPort + "/healthz"
	client := &http.Client{Timeout: 1 * time.Second}
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-probeCtx.Done():
			return probeCtx.Err()
		case <-ticker.C:
			req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, url, nil)
			if err != nil {
				return err
			}
			resp, err := client.Do(req)
			if err == nil {
				_ = resp.Body.Close()
				if resp.StatusCode == http.StatusOK {
					return nil
				}
			}
		}
	}
}

// isMissingImageErr matches the Docker "No such image" surface so the
// helper's "did you forget to build the image?" hint surfaces precisely
// instead of getting swallowed under a generic startup error.
func isMissingImageErr(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	switch {
	case strings.Contains(msg, "No such image"),
		strings.Contains(msg, "no such image"),
		strings.Contains(msg, "not found: manifest unknown"),
		strings.Contains(msg, "image not known"),
		strings.Contains(msg, "pull access denied"),
		strings.Contains(msg, "repository does not exist"):
		return true
	}
	return errors.Is(err, errImageNotFoundSentinel)
}

// errImageNotFoundSentinel is reserved for an explicit "image-missing"
// signal callers can wrap. We don't currently produce it ourselves but
// expose the matcher so a future fixture refactor can opt into the same
// hint surface without re-implementing isMissingImageErr.
var errImageNotFoundSentinel = errors.New("auditorcontainer: client-auditor image not found locally")

// stripDockerStreamHeader removes the 8-byte multiplex header that
// Docker prepends to each frame of an Exec stdout/stderr stream when
// the container has TTY=false (the default). The header layout is
// (stream-id, 0, 0, 0, frame-len-be32). We strip every header in the
// byte stream defensively so the returned bytes are usable as JSON
// even when stderr was interleaved.
func stripDockerStreamHeader(b []byte) []byte {
	out := make([]byte, 0, len(b))
	for len(b) >= 8 {
		hdr0 := b[0]
		// Stream IDs are 1 (stdout), 2 (stderr), or 3 (stdin). Anything
		// else is plain content (the API call returned an unmuxed
		// stream).
		if hdr0 != 1 && hdr0 != 2 && hdr0 != 3 {
			out = append(out, b...)
			return out
		}
		size := int(b[4])<<24 | int(b[5])<<16 | int(b[6])<<8 | int(b[7])
		if size == 0 || size > len(b)-8 {
			out = append(out, b[8:]...)
			return out
		}
		out = append(out, b[8:8+size]...)
		b = b[8+size:]
	}
	out = append(out, b...)
	return out
}
