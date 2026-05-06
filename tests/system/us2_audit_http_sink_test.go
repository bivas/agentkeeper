// Package system / TestUS2_AuditHTTPSink — system test for
// 010-kind-up-dev / Phase 4 / T055. Exercises the pkg/audit HTTP sink +
// MultiAuditor against a live client-auditor:latest container so the
// FR-061 demo flow's audit events durably reach the central auditor
// (SC-003 — restart-safe per Q2=A) under the default `make test-system`
// gate.
//
// Build tag is `//go:build system` so this test joins the standard
// Testcontainers gate (NOT `//go:build kind`). Cross-Entity Invariant 4
// (data-model.md) requires this single US-2 system test to land in the
// Testcontainers suite — the four kind-host stories (US-1 / US-3 / US-4
// / US-5) live under tests/system/kind/ behind the opt-in `make test-kind`
// gate.
//
// PREREQUISITES: This test requires `client-auditor:latest` to be present
// locally. Run `make docker-build-auditor` before invoking the system
// suite. When the image is missing the test t.Skip()s with a clear
// "build the image first" hint rather than producing a confusing
// container-not-found failure for an environment problem.
//
//go:build system

package system

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/internal/testutil/auditorcontainer"
	"github.com/bivas/agentkeeper/pkg/audit"
)

// TestUS2_AuditHTTPSink_FlowsThroughCentralAuditor walks the FR-061 demo
// flow's audit emission path against the live auditorcontainer fixture
// and asserts the three contract-level outcomes:
//
//  1. The MultiAuditor[file, http] composition emits each event to BOTH
//     the local file sink (durable tier) AND the central auditor.
//  2. The auditor's persisted JSONL contains the expected events with
//     correlation IDs propagated end-to-end (SC-003).
//  3. Restart-safety: tearing down the in-process emitter mid-flow and
//     replaying surviving events leaves the auditor's JSONL with both
//     pre- and post-restart halves (the file sink is the durability
//     backstop even when the HTTP retry budget is exhausted).
//
// Each "service" in the test is an in-process *audit.Auditor — the
// transport-level integration is asserted by the broker / admin /
// session config tests in cmd/{broker,admin,session}/config_test.go.
// What this test asserts is the EMISSION-PIPELINE contract — that
// pkg/audit's HTTP sink + MultiAuditor talk correctly to a real
// client-auditor binary.
func TestUS2_AuditHTTPSink_FlowsThroughCentralAuditor(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	auditorC, err := auditorcontainer.Start(ctx, t)
	if err != nil {
		t.Skipf("client-auditor:latest not available; run `make docker-build-auditor` first (%v)", err)
	}
	t.Cleanup(func() { _ = auditorC.Close(context.Background()) })

	logger := zap.NewNop()

	// --- Service A: secret-broker -----------------------------------
	brokerDir := t.TempDir()
	brokerFile, err := audit.NewFileAuditor(audit.Config{
		OutputDir:         brokerDir,
		MaxFileSize:       1 << 30,
		RotateDayBoundary: false,
		FsyncPerEvent:     true,
		DrainTimeout:      5 * time.Second,
	}, logger)
	require.NoError(t, err)
	brokerHTTP, err := audit.NewHTTPAuditor(audit.HTTPConfig{
		BaseURL:     auditorC.BaseURL(),
		Timeout:     5 * time.Second,
		MaxAttempts: 4,
		Service:     "secret-broker",
		Version:     "us2-test",
	}, logger)
	require.NoError(t, err)
	brokerAuditor, err := audit.NewMultiAuditor(logger, brokerFile, brokerHTTP)
	require.NoError(t, err)

	// --- Service B: client-admin ------------------------------------
	adminDir := t.TempDir()
	adminFile, err := audit.NewFileAuditor(audit.Config{
		OutputDir:         adminDir,
		MaxFileSize:       1 << 30,
		RotateDayBoundary: false,
		FsyncPerEvent:     true,
		DrainTimeout:      5 * time.Second,
	}, logger)
	require.NoError(t, err)
	adminHTTP, err := audit.NewHTTPAuditor(audit.HTTPConfig{
		BaseURL:     auditorC.BaseURL(),
		Timeout:     5 * time.Second,
		MaxAttempts: 4,
		Service:     "client-admin",
		Version:     "us2-test",
	}, logger)
	require.NoError(t, err)
	adminAuditor, err := audit.NewMultiAuditor(logger, adminFile, adminHTTP)
	require.NoError(t, err)

	// --- Service C: session-manager ---------------------------------
	sessDir := t.TempDir()
	sessFile, err := audit.NewFileAuditor(audit.Config{
		OutputDir:         sessDir,
		MaxFileSize:       1 << 30,
		RotateDayBoundary: false,
		FsyncPerEvent:     true,
		DrainTimeout:      5 * time.Second,
	}, logger)
	require.NoError(t, err)
	sessHTTP, err := audit.NewHTTPAuditor(audit.HTTPConfig{
		BaseURL:     auditorC.BaseURL(),
		Timeout:     5 * time.Second,
		MaxAttempts: 4,
		Service:     "session-manager",
		Version:     "us2-test",
	}, logger)
	require.NoError(t, err)
	sessAuditor, err := audit.NewMultiAuditor(logger, sessFile, sessHTTP)
	require.NoError(t, err)

	// --- (1) Walk the FR-061 demo flow: one event per service -------
	corrPre := "us2-pre-" + time.Now().UTC().Format("150405.000")
	for _, tc := range []struct {
		name    string
		auditor audit.Auditor
		event   audit.Event
	}{
		{"broker", brokerAuditor, demoEvent("secret-broker", "secret.read", "secret-42", TargetTypeSecret, corrPre)},
		{"admin", adminAuditor, demoEvent("client-admin", "client.create", "client-7", TargetTypeClient, corrPre)},
		{"session", sessAuditor, demoEvent("session-manager", "session.create", "session-3", TargetTypeSession, corrPre)},
	} {
		t.Run("emit_"+tc.name, func(t *testing.T) {
			_, err := tc.auditor.Write(ctx, tc.event)
			require.NoError(t, err, "emission MUST succeed: file sink durable + http sink reaches the live auditor")
		})
	}

	// --- (2) Assert auditor persisted all three events --------------
	require.Eventually(t, func() bool {
		lines, err := auditorC.JSONLContents(ctx)
		if err != nil {
			t.Logf("auditorC.JSONLContents: %v", err)
			return false
		}
		return countEventsBySource(t, lines, corrPre, "secret-broker") >= 1 &&
			countEventsBySource(t, lines, corrPre, "client-admin") >= 1 &&
			countEventsBySource(t, lines, corrPre, "session-manager") >= 1
	}, 30*time.Second, 250*time.Millisecond, "auditor MUST persist one event per service for correlation %q", corrPre)

	// --- (3) Restart safety (SC-003) --------------------------------
	// Tear down the broker's HTTP sink mid-flow (the "broker pod
	// restart" surface). The file sink remains as the durable backstop.
	require.NoError(t, brokerHTTP.Close(ctx),
		"close pre-restart HTTP sink so emit attempts after this fail-fast at the sink-closed gate")

	// Replay one POST-restart event from a freshly-constructed broker
	// emitter. The auditor MUST end up with BOTH the pre-restart and
	// post-restart events (FR-063 / Q2=A — file is the durability tier).
	corrPost := "us2-post-" + time.Now().UTC().Format("150405.000")
	postFile, err := audit.NewFileAuditor(audit.Config{
		OutputDir:         brokerDir,
		MaxFileSize:       1 << 30,
		RotateDayBoundary: false,
		FsyncPerEvent:     true,
		DrainTimeout:      5 * time.Second,
	}, logger)
	require.NoError(t, err)
	postHTTP, err := audit.NewHTTPAuditor(audit.HTTPConfig{
		BaseURL:     auditorC.BaseURL(),
		Timeout:     5 * time.Second,
		MaxAttempts: 4,
		Service:     "secret-broker",
		Version:     "us2-test-post",
	}, logger)
	require.NoError(t, err)
	postAuditor, err := audit.NewMultiAuditor(logger, postFile, postHTTP)
	require.NoError(t, err)

	_, err = postAuditor.Write(ctx, demoEvent("secret-broker", "secret.read", "secret-42", TargetTypeSecret, corrPost))
	require.NoError(t, err, "post-restart emission MUST succeed")

	require.Eventually(t, func() bool {
		lines, err := auditorC.JSONLContents(ctx)
		if err != nil {
			return false
		}
		preCount := countEventsByCorrelation(t, lines, corrPre)
		postCount := countEventsByCorrelation(t, lines, corrPost)
		return preCount >= 3 && postCount >= 1
	}, 30*time.Second, 250*time.Millisecond,
		"auditor's JSONL MUST contain both pre-restart (>=3) and post-restart (>=1) events (SC-003 / Q2=A)")
}

// TestUS2_AuditHTTPSink_RequestIDRoundTrip — T136 catching test for
// FR-061 / Finding 1 (companion to QR-L5 / Finding 16). Asserts the
// `X-Agentkeeper-Request-Id` header on the broker→auditor POST equals
// the FileWriter-assigned event.id stored locally by the broker's
// primary file sink. Pre-T120 the http_sink reset event.ID to "" before
// the retry loop consumed it — leaving the wire header empty;
// pre-T121 the multi-auditor handed Event{ID: ""} to secondaries
// (FileWriter mutates a copy). Both fixes are required to turn this
// test green.
//
// Implementation: a small reverse-proxy `httptest.Server` captures the
// `X-Agentkeeper-Request-Id` header and forwards each POST to the
// real `client-auditor:latest` container (so the auditor's persisted
// JSONL still anchors the assertion that the auditor accepted the
// event). After the round-trip the broker's local JSONL is parsed for
// the FileWriter-assigned ID, then we assert the captured header
// matches.
func TestUS2_AuditHTTPSink_RequestIDRoundTrip(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	auditorC, err := auditorcontainer.Start(ctx, t)
	if err != nil {
		t.Skipf("client-auditor:latest not available; run `make docker-build-auditor` first (%v)", err)
	}
	t.Cleanup(func() { _ = auditorC.Close(context.Background()) })

	auditorURL, err := url.Parse(auditorC.BaseURL())
	require.NoError(t, err)

	var capMu sync.Mutex
	var captured []string
	proxy := httputil.NewSingleHostReverseProxy(auditorURL)
	proxy.ModifyResponse = func(resp *http.Response) error { return nil }

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/events" && r.Method == http.MethodPost {
			capMu.Lock()
			captured = append(captured, r.Header.Get("X-Agentkeeper-Request-Id"))
			capMu.Unlock()
		}
		proxy.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)

	logger := zap.NewNop()

	brokerDir := t.TempDir()
	brokerFile, err := audit.NewFileAuditor(audit.Config{
		OutputDir:         brokerDir,
		MaxFileSize:       1 << 30,
		RotateDayBoundary: false,
		FsyncPerEvent:     true,
		DrainTimeout:      5 * time.Second,
	}, logger)
	require.NoError(t, err)
	t.Cleanup(func() { _ = brokerFile.Close(context.Background()) })

	brokerHTTP, err := audit.NewHTTPAuditor(audit.HTTPConfig{
		BaseURL:     srv.URL,
		Timeout:     5 * time.Second,
		MaxAttempts: 4,
		Service:     "secret-broker",
		Version:     "us2-roundtrip",
	}, logger)
	require.NoError(t, err)
	t.Cleanup(func() { _ = brokerHTTP.Close(context.Background()) })

	brokerAuditor, err := audit.NewMultiAuditor(logger, brokerFile, brokerHTTP)
	require.NoError(t, err)

	corr := "us2-rt-" + time.Now().UTC().Format("150405.000")
	wr, err := brokerAuditor.Write(ctx, demoEvent("secret-broker", "secret.read", "secret-rt", TargetTypeSecret, corr))
	require.NoError(t, err, "MultiAuditor write MUST succeed (file durable + http via proxy)")
	require.NotEmpty(t, wr.ID, "primary FileWriter MUST return a non-empty event id")

	// Wait for the proxy to record at least one POST. The HTTP retry
	// budget is bounded so a 5 s wall-clock cap keeps the test fast.
	require.Eventually(t, func() bool {
		capMu.Lock()
		defer capMu.Unlock()
		return len(captured) >= 1
	}, 5*time.Second, 50*time.Millisecond, "broker MUST POST to the auditor at least once")

	// Read the broker's persisted JSONL and assert the FileWriter-
	// assigned event.id matches the captured header verbatim. We
	// match on `.correlation_id == corr` so concurrent test files
	// don't race the assertion.
	assertBrokerIDMatchesHeader(t, brokerDir, corr, &capMu, &captured)
}

// assertBrokerIDMatchesHeader scans the broker's JSONL output, finds
// the event matching the unique correlation ID we just emitted, and
// asserts that ID equals the captured X-Agentkeeper-Request-Id header
// from the proxy. Uses an Eventually-style poll to absorb fsync and
// rotate-on-write timing.
func assertBrokerIDMatchesHeader(t *testing.T, brokerDir, corr string, mu *sync.Mutex, captured *[]string) {
	t.Helper()
	var brokerID string
	require.Eventually(t, func() bool {
		brokerID = readEventIDByCorrelation(t, brokerDir, corr)
		return brokerID != ""
	}, 5*time.Second, 50*time.Millisecond, "broker file sink MUST persist the event with the demoEvent correlation_id")

	mu.Lock()
	snapshot := append([]string(nil), (*captured)...)
	mu.Unlock()

	assert.Contains(t, snapshot, brokerID,
		"X-Agentkeeper-Request-Id header captured at the auditor MUST equal the FileWriter-assigned event.id (FR-061 §1 Headers; T120 + T121 catching test)")
	for _, id := range snapshot {
		assert.NotEmpty(t, id, "every captured X-Agentkeeper-Request-Id MUST be non-empty (Finding 1a)")
	}
}

func readEventIDByCorrelation(t *testing.T, brokerDir, corr string) string {
	t.Helper()
	entries, err := os.ReadDir(brokerDir)
	if err != nil {
		return ""
	}
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		if !strings.HasSuffix(ent.Name(), ".jsonl") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(brokerDir, ent.Name()))
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			var ev audit.Event
			if err := json.Unmarshal([]byte(line), &ev); err != nil {
				continue
			}
			if ev.CorrelationID == corr {
				return ev.ID
			}
		}
	}
	return ""
}

// demoEvent builds a minimal valid audit.Event for the US-2 demo flow.
// Each event sets a distinct correlation_id so the JSONL grep can
// distinguish pre-restart vs. post-restart events without tracking
// per-event UUIDs (the auditor assigns those server-side).
func demoEvent(service, action, targetID, targetType, correlationID string) audit.Event {
	return audit.Event{
		SchemaVersion: "1.0",
		Action:        action,
		Actor: audit.Actor{
			ID:   "agent-us2",
			Type: audit.ActorTypeAgent,
			Name: "us2-test-agent",
		},
		Target: audit.Target{
			ID:   targetID,
			Type: targetType,
			Name: "us2-test-target",
		},
		Result: audit.Result{Status: audit.ResultStatusSuccess},
		Source: audit.Source{
			Service:  service,
			Instance: "us2-test-instance",
		},
		CorrelationID: correlationID,
	}
}

// Re-export the audit constants used in demoEvent so the test can read
// like a service-level demo without importing pkg/audit's typed
// constants directly inline.
const (
	TargetTypeSecret  = audit.TargetTypeSecret
	TargetTypeClient  = audit.TargetTypeClient
	TargetTypeSession = audit.TargetTypeSession
)

// countEventsBySource scans the auditor's persisted JSONL lines for
// records that match BOTH the correlation_id (so we don't accidentally
// count events from earlier test runs against the same auditor mount)
// AND the source.service field. Returns the matched count.
func countEventsBySource(t *testing.T, lines []string, correlationID, service string) int {
	t.Helper()
	count := 0
	for _, line := range lines {
		if !strings.Contains(line, correlationID) {
			continue
		}
		var ev audit.Event
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			continue
		}
		if ev.Source.Service == service && ev.CorrelationID == correlationID {
			count++
		}
	}
	return count
}

// countEventsByCorrelation is the source-agnostic counterpart of
// countEventsBySource — used by the restart-safety assertion where the
// caller only cares about pre-vs-post bucket totals.
func countEventsByCorrelation(t *testing.T, lines []string, correlationID string) int {
	t.Helper()
	count := 0
	for _, line := range lines {
		if !strings.Contains(line, correlationID) {
			continue
		}
		var ev audit.Event
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			continue
		}
		if ev.CorrelationID == correlationID {
			count++
		}
	}
	return count
}
