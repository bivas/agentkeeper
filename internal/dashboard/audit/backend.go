package audit

import (
	"context"
	"io"
	"net/http"
)

// Backend is the downstream seam for client-auditor read fan-out.
type Backend interface {
	Query(ctx context.Context, rawQuery string) (int, http.Header, io.ReadCloser, error)
	Export(ctx context.Context, rawQuery string) (int, http.Header, io.ReadCloser, error)
}
