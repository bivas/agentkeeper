package audit

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"

	"github.com/bivas/agentkeeper/internal/dashboard/identity"
)

// ErrAuditorUnavailable indicates client-auditor could not satisfy the request.
var ErrAuditorUnavailable = errors.New("client-auditor unavailable")

type httpAuditBackend struct {
	baseURL           string
	queryClient       *http.Client
	exportClient      *http.Client
	downstreamHeaders identity.DownstreamHeaders
	propagator        propagation.TextMapPropagator
}

// NewHTTPAuditBackend constructs an AuditBackend that fans out to client-auditor read endpoints.
func NewHTTPAuditBackend(
	baseURL string,
	queryTimeout time.Duration,
	downstream identity.DownstreamHeaders,
) AuditBackend {
	return &httpAuditBackend{
		baseURL:           baseURL,
		queryClient:       &http.Client{Timeout: queryTimeout},
		exportClient:      &http.Client{},
		downstreamHeaders: downstream,
		propagator:        otel.GetTextMapPropagator(),
	}
}

// Query fans out GET /v1/events with the raw query string forwarded verbatim.
func (b *httpAuditBackend) Query(ctx context.Context, rawQuery string) (int, http.Header, io.ReadCloser, error) {
	return b.do(ctx, b.queryClient, "/v1/events", rawQuery)
}

// Export fans out GET /v1/events/export with the raw query string forwarded verbatim.
func (b *httpAuditBackend) Export(ctx context.Context, rawQuery string) (int, http.Header, io.ReadCloser, error) {
	return b.do(ctx, b.exportClient, "/v1/events/export", rawQuery)
}

func (b *httpAuditBackend) do(
	ctx context.Context,
	client *http.Client,
	path string,
	rawQuery string,
) (int, http.Header, io.ReadCloser, error) {
	url := b.baseURL + path
	if rawQuery != "" {
		url += "?" + rawQuery
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, nil, nil, fmt.Errorf("%w: %w", ErrAuditorUnavailable, err)
	}

	identity.InjectDownstream(ctx, req, b.downstreamHeaders)
	b.propagator.Inject(ctx, propagation.HeaderCarrier(req.Header))

	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, nil, fmt.Errorf("%w: %w", ErrAuditorUnavailable, err)
	}

	return resp.StatusCode, resp.Header.Clone(), resp.Body, nil
}
