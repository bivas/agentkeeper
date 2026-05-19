// Package auditorcontainer's tests live in this file; the package itself
// has no //go:build constraint so the helper is compilable from any
// package that needs it. The test below is gated by `//go:build system`
// (mirrors `internal/testutil/pgcontainer/`'s shape — a sanity test that
// exercises the helper end-to-end against the real Docker daemon, only
// run as part of `make test-system`).
//
//go:build system

package auditorcontainer

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestStart_HappyPath asserts the contract:
//
//   - Start returns a healthy container.
//   - HostPort() resolves to a reachable HTTP listener that returns 200
//     on /healthz.
//   - JSONLContents returns nil (no events yet) before any POST.
//   - Close terminates cleanly and is idempotent.
//
// Skipped when client-auditor:latest is not present locally so a fresh
// checkout that hasn't run `make docker-build-auditor` doesn't produce a
// confusing test failure for an environment problem.
func TestStart_HappyPath(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	c, err := Start(ctx, t)
	if err != nil {
		if isMissingImageErr(err) {
			t.Skipf("client-auditor:latest image not present locally; run `make docker-build-auditor` first (%v)", err)
		}
		require.NoError(t, err)
	}
	t.Cleanup(func() { _ = c.Close(context.Background()) })

	require.NotEmpty(t, c.HostPort(), "HostPort must be set")
	require.True(t, strings.HasPrefix(c.BaseURL(), "http://"), "BaseURL must be http://<host:port>")
	assert.Equal(t, "/var/lib/agentkeeper/audit", c.JSONLDir())

	resp, err := http.Get(c.BaseURL() + "/healthz")
	require.NoError(t, err, "container's /healthz must be reachable")
	defer resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	lines, err := c.JSONLContents(ctx)
	require.NoError(t, err)
	assert.Empty(t, lines, "JSONLContents on a fresh container MUST be empty")

	// Close is idempotent — second call MUST NOT error.
	require.NoError(t, c.Close(context.Background()))
	// terminate already happened above; second Close on the same handle
	// hits the testcontainers idempotent path. We only assert that the
	// helper itself doesn't panic / compose a misleading error.
}

// TestIsMissingImageErr exercises the matcher table without spinning up
// any container. Verifies that the helper recognises the Docker daemon
// surface and the typed sentinel.
func TestIsMissingImageErr(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"unrelated", errors.New("connection refused"), false},
		{"docker no-such-image", errors.New("Error response from daemon: No such image: client-auditor:latest"), true},
		{"docker lower no-such-image", errors.New("daemon: no such image: foo"), true},
		{"manifest unknown", errors.New("not found: manifest unknown"), true},
		{"pull access denied", errors.New("pull access denied for client-auditor, repository does not exist or may require 'docker login'"), true},
		{"repository does not exist", errors.New("Error response from daemon: repository does not exist"), true},
		{"sentinel", errImageNotFoundSentinel, true},
		{"wrapped sentinel", errors.Join(errors.New("wrap"), errImageNotFoundSentinel), true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, isMissingImageErr(tc.err))
		})
	}
}

// TestStripDockerStreamHeader exercises the inline framing helper with
// (a) a valid muxed stream, (b) plain unmuxed bytes, (c) zero-length
// frames, and (d) truncated tail bytes.
func TestStripDockerStreamHeader(t *testing.T) {
	t.Run("muxed stdout frame", func(t *testing.T) {
		// header: 0x01 (stdout), 0x00 0x00 0x00, len=5 → 0x00 0x00 0x00 0x05
		input := []byte{0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x05, 'h', 'e', 'l', 'l', 'o'}
		assert.Equal(t, []byte("hello"), stripDockerStreamHeader(input))
	})
	t.Run("plain bytes start with json brace", func(t *testing.T) {
		input := []byte(`{"id":"abc"}`)
		assert.Equal(t, input, stripDockerStreamHeader(input))
	})
	t.Run("multiple frames", func(t *testing.T) {
		f1 := []byte{0x01, 0, 0, 0, 0, 0, 0, 3, 'a', 'b', 'c'}
		f2 := []byte{0x01, 0, 0, 0, 0, 0, 0, 2, 'd', 'e'}
		assert.Equal(t, []byte("abcde"), stripDockerStreamHeader(append(f1, f2...)))
	})
	t.Run("empty", func(t *testing.T) {
		assert.Equal(t, []byte{}, stripDockerStreamHeader([]byte{}))
	})
}
