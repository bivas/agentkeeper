//go:build system

package system

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestUS_BFFAudit_QueryUpstreamUnavailable_Returns502 covers Scenario 7 for the query
// path: when the auditor is unreachable the BFF must return 502 upstream_unavailable.
func TestUS_BFFAudit_QueryUpstreamUnavailable_Returns502(t *testing.T) {
	deadAuditor := httptest.NewServer(http.NotFoundHandler())
	deadAuditor.Close()

	env := setupBFFAuditQueryEnv(t, deadAuditor.URL)

	params := url.Values{
		"start": {time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)},
		"end":   {time.Now().UTC().Add(time.Hour).Format(time.RFC3339)},
	}

	resp := env.getAuditEvents(t, params)
	defer resp.Body.Close()

	require.Equal(t, http.StatusBadGateway, resp.StatusCode)

	var body map[string]string
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
	assert.Equal(t, "upstream_unavailable", body["error"])
}

// TestUS_BFFAudit_ExportUpstreamUnavailable_Returns502 covers Scenario 7 for the export
// path: when the auditor is unreachable the BFF must return 502 upstream_unavailable.
func TestUS_BFFAudit_ExportUpstreamUnavailable_Returns502(t *testing.T) {
	deadAuditor := httptest.NewServer(http.NotFoundHandler())
	deadAuditor.Close()

	env := setupBFFAuditExportEnv(t, deadAuditor.URL)

	params := url.Values{
		"format": {"jsonl"},
		"start":  {time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)},
		"end":    {time.Now().UTC().Add(time.Hour).Format(time.RFC3339)},
	}

	resp := env.getAuditExport(t, params)
	defer resp.Body.Close()

	require.Equal(t, http.StatusBadGateway, resp.StatusCode)

	var body map[string]string
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
	assert.Equal(t, "upstream_unavailable", body["error"])
}

// TestUS_BFFAudit_ExportMidStreamAbort_ConnectionClosed covers Scenario 6: when the
// upstream auditor abruptly closes the connection after sending partial data, the BFF
// must abort its own connection (via panic(http.ErrAbortHandler)) without hanging.
// The Go HTTP server recovers the panic and closes the downstream connection.
func TestUS_BFFAudit_ExportMidStreamAbort_ConnectionClosed(t *testing.T) {
	started := make(chan struct{}, 1)

	misbehavingAuditor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/x-ndjson")
		w.Header().Set("Content-Disposition", `attachment; filename="audit-export.jsonl"`)
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprint(w, `{"id":"evt-1","action":"mid-stream-test"}`)
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		select {
		case started <- struct{}{}:
		default:
		}
		panic(http.ErrAbortHandler)
	}))
	defer misbehavingAuditor.Close()

	env := setupBFFAuditExportEnv(t, misbehavingAuditor.URL)

	params := url.Values{
		"format": {"jsonl"},
		"start":  {time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)},
		"end":    {time.Now().UTC().Add(time.Hour).Format(time.RFC3339)},
	}

	req, err := http.NewRequest(http.MethodGet, env.bffBaseURL+"/api/audit/events/export?"+params.Encode(), nil)
	require.NoError(t, err)
	withOperatorHeaders(req, "Test Operator", "test@example.com")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		// Connection refused or reset before any response headers arrived —
		// the BFF aborted before writing headers. This is acceptable.
		return
	}
	defer resp.Body.Close()

	// The BFF sent 200 headers before discovering the upstream abort.
	require.Equal(t, http.StatusOK, resp.StatusCode)

	// Draining the body should either surface a read error (connection reset by peer)
	// or return truncated data. Either way the request must not hang.
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = io.ReadAll(resp.Body)
	}()

	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("reading export response body after mid-stream abort took too long — possible hang")
	}

	// Verify the misbehaving auditor was actually reached.
	select {
	case <-started:
	default:
		t.Fatal("misbehaving auditor was not called")
	}
}
