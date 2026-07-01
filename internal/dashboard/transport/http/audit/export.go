package audit

import (
	"errors"
	"io"
	"net/http"

	dashboardaudit "github.com/bivas/agentkeeper/internal/dashboard/audit"
	"go.uber.org/zap"
)

const streamBufSize = 32 * 1024

// ExportHandler fans out GET /api/audit/events/export to client-auditor. It is structurally
// unwired from any audit emitter (FR-007) and streams the downstream response without buffering.
type ExportHandler struct {
	backend dashboardaudit.Backend
	obs     *Observability
}

// NewExportHandler constructs the audit export streaming proxy handler.
func NewExportHandler(backend dashboardaudit.Backend, obs *Observability) http.Handler {
	return &ExportHandler{backend: backend, obs: obs}
}

func (h *ExportHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	rawQuery := r.URL.RawQuery

	h.obs.LogExportStarted()

	status, hdr, body, err := h.backend.Export(ctx, rawQuery)
	if err != nil {
		h.obs.RecordExport(ctx, OutcomeUpstreamError)
		writeUpstreamUnavailable(w)
		return
	}
	defer func() { _ = body.Close() }()

	if status != http.StatusOK {
		outcome := exportOutcome(status)
		h.obs.RecordExport(ctx, outcome)
		if err := relayResponse(w, status, hdr, body); err != nil {
			h.obs.LogExportRelayWriteError(zap.Error(err))
		}
		return
	}

	if ct := hdr.Get("Content-Type"); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	if cd := hdr.Get("Content-Disposition"); cd != "" {
		w.Header().Set("Content-Disposition", cd)
	}
	w.WriteHeader(http.StatusOK)

	// Commit the response headers immediately in chunked mode before writing any
	// body bytes. Without this flush, Go's net/http server can observe the entire
	// small body during finishRequest and retrospectively set Content-Length,
	// violating the streaming contract (FR-005 / SC-003).
	if flusher, ok := w.(http.Flusher); ok {
		flusher.Flush()
	}

	if err := streamCopy(w, body); err != nil {
		h.obs.LogExportProxyReadError(zap.Error(err))
		h.obs.RecordExport(ctx, OutcomeError)
		panic(http.ErrAbortHandler)
	}

	h.obs.RecordExport(ctx, OutcomeOK)
	h.obs.LogExportCompleted()
}

func exportOutcome(status int) string {
	switch {
	case status >= 200 && status < 300:
		return OutcomeOK
	case status >= 400 && status < 500:
		return OutcomeClientError
	default:
		return OutcomeUpstreamError
	}
}

func streamCopy(w http.ResponseWriter, src io.Reader) error {
	buf := make([]byte, streamBufSize)
	flusher, canFlush := w.(http.Flusher)

	for {
		nr, er := src.Read(buf)
		if nr > 0 {
			nw, ew := w.Write(buf[:nr])
			if ew != nil {
				return ew
			}
			if nr != nw {
				return io.ErrShortWrite
			}
			if canFlush {
				flusher.Flush()
			}
		}
		if er != nil {
			if errors.Is(er, io.EOF) {
				return nil
			}
			return er
		}
	}
}
