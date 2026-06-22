package audit

import (
	"errors"
	"io"
	"net/http"

	dashboardaudit "github.com/bivas/agentkeeper/internal/dashboard/audit"
)

// QueryHandler fans out GET /api/audit/events to client-auditor. It is structurally
// unwired from any audit emitter (FR-007) and relays the downstream response unchanged.
// Live-tail after_id passthrough is guarded by TestQueryHandler_LiveTailRegressionGuard.
type QueryHandler struct {
	backend dashboardaudit.AuditBackend
	obs     *Observability
}

// NewQueryHandler constructs the audit query fan-out handler.
func NewQueryHandler(backend dashboardaudit.AuditBackend, obs *Observability) http.Handler {
	return &QueryHandler{backend: backend, obs: obs}
}

func (h *QueryHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rawQuery := r.URL.RawQuery

	status, hdr, body, err := h.backend.Query(ctx, rawQuery)
	if err != nil {
		if errors.Is(err, dashboardaudit.ErrAuditorUnavailable) {
			h.obs.RecordQuery(ctx, OutcomeUpstreamError)
			h.obs.LogQueryProxied()
			writeUpstreamUnavailable(w)
			return
		}
		h.obs.RecordQuery(ctx, OutcomeUpstreamError)
		h.obs.LogQueryProxied()
		writeUpstreamUnavailable(w)
		return
	}
	defer func() { _ = body.Close() }()

	outcome := queryOutcome(status)
	h.obs.RecordQuery(ctx, outcome)
	h.obs.LogQueryProxied()

	relayResponse(w, status, hdr, body)
}

func queryOutcome(status int) string {
	switch {
	case status >= 200 && status < 300:
		return OutcomeOK
	case status >= 400 && status < 500:
		return OutcomeClientError
	default:
		return OutcomeUpstreamError
	}
}

func relayResponse(w http.ResponseWriter, status int, hdr http.Header, body io.Reader) {
	if ct := hdr.Get("Content-Type"); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	w.WriteHeader(status)
	_, _ = io.Copy(w, body)
}

func writeUpstreamUnavailable(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusBadGateway)
	_, _ = w.Write([]byte(`{"error":"upstream_unavailable","message":"client-auditor is temporarily unavailable"}`))
}
