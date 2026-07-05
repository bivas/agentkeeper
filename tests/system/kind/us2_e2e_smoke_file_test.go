//go:build kind

// T016: US2 live-data smoke on the file default — make e2e-smoke exits 0 and
// client-auditor holds a paired operator-intent (dashboard-api api_key.create)
// + downstream service (session-manager apikey.created) audit event sharing
// one non-empty correlation_id. Live-cluster analogue of #38's
// assertPairedAuditStep (tests/system/us_bff_users_onboarding_e2e_test.go).
package kind

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os/exec"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const e2eUS2ClusterName = "agentkeeper-test-e2e-us2"

const (
	e2eUS2DashboardPort = 29090
	e2eUS2BrokerPort    = 29080
	e2eUS2AdminPort     = 29081
	e2eUS2SessionPort   = 29082
	e2eUS2AuditorPort   = 29088
	// e2eUS2QueryAuditorPort is a dedicated port-forward for the test's own
	// post-smoke audit query, kept distinct from the smoke script's
	// KIND_PORT_AUDITOR so the two forwards never collide.
	e2eUS2QueryAuditorPort = 29188

	e2eUS2OperatorName  = "US2 Smoke Operator"
	e2eUS2OperatorEmail = "us2-smoke@agentkeeper.local"
)

// TestE2EUS2_SmokeFileDefaultAuditPair brings up the file-default stack,
// runs `make e2e-smoke`, then independently queries client-auditor to assert
// the paired operator-intent + downstream service audit events share one
// non-empty correlation_id (FR-014 / SC-003).
func TestE2EUS2_SmokeFileDefaultAuditPair(t *testing.T) {
	if testing.Short() {
		t.Skip("e2e US2 smoke is long-running; skipped under -short")
	}
	for _, bin := range []string{"kind", "kubectl", "docker", "make", "curl", "jq"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("%s binary not on PATH: %v", bin, err)
		}
	}

	root := repoRoot(t)
	env := map[string]string{
		"KIND_CLUSTER_NAME":      e2eUS2ClusterName,
		"KB_NAMESPACE":           "agentkeeper",
		"PROVIDER":               "file",
		"E2E_PORT_DASHBOARD":     fmt.Sprintf("%d", e2eUS2DashboardPort),
		"KIND_PORT_BROKER":       fmt.Sprintf("%d", e2eUS2BrokerPort),
		"KIND_PORT_ADMIN":        fmt.Sprintf("%d", e2eUS2AdminPort),
		"KIND_PORT_SESSION":      fmt.Sprintf("%d", e2eUS2SessionPort),
		"KIND_PORT_AUDITOR":      fmt.Sprintf("%d", e2eUS2AuditorPort),
		"E2E_DEV_OPERATOR_NAME":  e2eUS2OperatorName,
		"E2E_DEV_OPERATOR_EMAIL": e2eUS2OperatorEmail,
	}

	tearCtx, tearCancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer tearCancel()
	_, _ = runMake(t, tearCtx, root, env, "e2e-down")
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		_, _ = runMake(t, ctx, root, env, "e2e-down")
	})

	upCtx, upCancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer upCancel()
	upOut, upErr := runMake(t, upCtx, root, env, "e2e-up")
	require.NoErrorf(t, upErr, "make e2e-up failed: %s", upOut)

	// Run the live-data smoke round trip. smoke.sh owns its own port-forwards
	// and tears them down on exit, so no forwards are held across this call.
	smokeStart := time.Now().UTC()
	smokeCtx, smokeCancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer smokeCancel()
	smokeOut, smokeErr := runMake(t, smokeCtx, root, env, "e2e-smoke")
	require.NoErrorf(t, smokeErr, "make e2e-smoke failed: %s", smokeOut)
	require.Contains(t, smokeOut, "e2e-smoke", "expected e2e-smoke progress lines")
	smokeEnd := time.Now().UTC()

	// Independently query client-auditor for the paired audit events.
	ctxName := "kind-" + e2eUS2ClusterName
	ns := "agentkeeper"
	startServicePortForward(t, ctxName, ns, "client-auditor",
		e2eUS2QueryAuditorPort, 8088)

	auditorHealth := fmt.Sprintf("http://localhost:%d/healthz", e2eUS2QueryAuditorPort)
	require.Eventually(t, func() bool {
		reqCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, auditorHealth, nil)
		if err != nil {
			return false
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return false
		}
		defer resp.Body.Close()
		return resp.StatusCode >= 200 && resp.StatusCode < 300
	}, 30*time.Second, 250*time.Millisecond,
		"client-auditor query port-forward never became reachable")

	auditorURL := fmt.Sprintf("http://localhost:%d/v1/events", e2eUS2QueryAuditorPort)

	// Query a window that brackets the smoke run. Pad both ends so the
	// auditor's bounded write/flush latency and any clock skew are covered.
	windowStart := smokeStart.Add(-2 * time.Minute)
	windowEnd := smokeEnd.Add(2 * time.Minute)

	var intent correlationEvent
	require.Eventually(t, func() bool {
		events := queryAuditEvents(t, auditorURL, windowStart, windowEnd, url.Values{
			"source_service": {"dashboard-api"},
			"action":         {"api_key.create"},
		})
		for _, ev := range events {
			if ev.Actor.Name == e2eUS2OperatorName && ev.CorrelationID != "" {
				intent = ev
				return true
			}
		}
		return false
	}, 30*time.Second, 500*time.Millisecond,
		"no dashboard-api api_key.create event for operator %q in window",
		e2eUS2OperatorName)
	require.NotEmpty(t, intent.CorrelationID, "intent event missing correlation_id")

	var downstream correlationEvent
	require.Eventually(t, func() bool {
		paired := queryAuditEvents(t, auditorURL, windowStart, windowEnd, url.Values{
			"correlation_id": {intent.CorrelationID},
		})
		for _, ev := range paired {
			if ev.Source.Service == "session-manager" && ev.Action == "apikey.created" {
				downstream = ev
				return true
			}
		}
		return false
	}, 30*time.Second, 500*time.Millisecond,
		"no session-manager apikey.created event sharing correlation_id %s",
		intent.CorrelationID)
	require.Equal(t, intent.CorrelationID, downstream.CorrelationID,
		"operator-intent and downstream audit must share one correlation_id")
	require.Equal(t, e2eUS2OperatorName, downstream.Actor.Name,
		"downstream event must carry the acting operator actor name")
}

// correlationEvent is the minimal audit event shape needed for the paired
// assertion (pkg/audit.Event: source.service, action, correlationId, actor.name).
type correlationEvent struct {
	Action        string `json:"action"`
	CorrelationID string `json:"correlationId"`
	Source        struct {
		Service string `json:"service"`
	} `json:"source"`
	Actor struct {
		Name string `json:"name"`
	} `json:"actor"`
}

// queryAuditEvents calls GET /v1/events with the given filters and a
// start/end window, returning the decoded items.
func queryAuditEvents(t *testing.T, baseURL string, start, end time.Time, filters url.Values) []correlationEvent {
	t.Helper()
	q := url.Values{}
	for k, vs := range filters {
		for _, v := range vs {
			q.Add(k, v)
		}
	}
	q.Set("start", start.UTC().Format(time.RFC3339Nano))
	q.Set("end", end.UTC().Format(time.RFC3339Nano))
	reqURL := baseURL + "?" + q.Encode()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	require.NoError(t, err)
	resp, err := http.DefaultClient.Do(req)
	require.NoErrorf(t, err, "GET %s failed", reqURL)
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Equalf(t, http.StatusOK, resp.StatusCode,
		"GET %s status %d: %s", reqURL, resp.StatusCode, string(body))

	var page struct {
		Items []correlationEvent `json:"items"`
	}
	require.NoErrorf(t, json.Unmarshal(body, &page),
		"decode audit events from %s: %s", reqURL, string(body))
	return page.Items
}
