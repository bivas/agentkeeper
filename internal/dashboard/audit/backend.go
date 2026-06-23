package audit

import (
	"context"
	"io"
	"net/http"
)

// AuditBackend is the downstream seam for client-auditor read fan-out.
type AuditBackend interface {
	Query(ctx context.Context, rawQuery string) (int, http.Header, io.ReadCloser, error)
	Export(ctx context.Context, rawQuery string) (int, http.Header, io.ReadCloser, error)
}
