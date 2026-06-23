package sessions

import (
	"context"
	"errors"
	"net"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/pkg/audit"
	"github.com/bivas/agentkeeper/pkg/operator"
)

type fakeSessionRevoker struct {
	outcome RevokeOutcome
	err     error
	calls   int
	lastID  uuid.UUID
}

func (f *fakeSessionRevoker) Revoke(_ context.Context, sessionID uuid.UUID, _ operator.Identity, _ string) (RevokeOutcome, error) {
	f.calls++
	f.lastID = sessionID
	if f.err != nil {
		return RevokeOutcome{}, f.err
	}
	out := f.outcome
	if out.SessionID == "" {
		out.SessionID = sessionID.String()
	}
	return out, nil
}

func testRevokeService(revoker SessionRevoker, auditor audit.Auditor) *Service {
	return NewService(ServiceDeps{
		Revoker: revoker,
		Auditor: auditor,
	})
}

func operatorCtx(name, email string) context.Context {
	return operator.WithIdentity(context.Background(), operator.Identity{Name: name, Email: email})
}

func TestRevoke_OutcomeStatusMapping(t *testing.T) {
	sessionID := uuid.New()

	tests := []struct {
		name           string
		input          string
		outcome        RevokeOutcome
		revokerErr     error
		wantStatus     int
		wantErr        func(t *testing.T, err error)
		wantRevoker    int
		wantResponse   bool
		wantAuditCount int
	}{
		{
			name:  "downstream_200_fresh",
			input: sessionID.String(),
			outcome: RevokeOutcome{
				SessionID:        sessionID.String(),
				Status:           "revoked",
				DownstreamStatus: http.StatusOK,
				Outcome:          RevokeResultSuccess,
			},
			wantStatus:     http.StatusOK,
			wantRevoker:    1,
			wantResponse:   true,
			wantAuditCount: 1,
		},
		{
			name:  "downstream_200_idempotent",
			input: sessionID.String(),
			outcome: RevokeOutcome{
				SessionID:        sessionID.String(),
				Status:           "revoked",
				DownstreamStatus: http.StatusOK,
				Outcome:          RevokeResultSuccess,
				Idempotent:       true,
			},
			wantStatus:     http.StatusOK,
			wantRevoker:    1,
			wantResponse:   true,
			wantAuditCount: 1,
		},
		{
			name:  "downstream_404",
			input: sessionID.String(),
			outcome: RevokeOutcome{
				SessionID:        sessionID.String(),
				DownstreamStatus: http.StatusNotFound,
				Outcome:          RevokeResultNotFound,
			},
			wantStatus:     http.StatusNotFound,
			wantRevoker:    1,
			wantAuditCount: 0,
			wantErr: func(t *testing.T, err error) {
				require.True(t, IsNotFoundError(err))
			},
		},
		{
			name:           "malformed_uuid",
			input:          "not-a-uuid",
			wantStatus:     http.StatusBadRequest,
			wantRevoker:    0,
			wantAuditCount: 0,
			wantErr: func(t *testing.T, err error) {
				require.True(t, IsValidationError(err))
			},
		},
		{
			name:  "downstream_503",
			input: sessionID.String(),
			outcome: RevokeOutcome{
				SessionID:        sessionID.String(),
				DownstreamStatus: http.StatusServiceUnavailable,
				Outcome:          RevokeResultUpstreamError,
			},
			wantStatus:     http.StatusBadGateway,
			wantRevoker:    1,
			wantAuditCount: 1,
			wantErr: func(t *testing.T, err error) {
				require.True(t, IsUpstreamError(err))
				var ue *UpstreamError
				require.ErrorAs(t, err, &ue)
				assert.Equal(t, http.StatusBadGateway, ue.StatusCode)
			},
		},
		{
			name:           "downstream_timeout",
			input:          sessionID.String(),
			revokerErr:     wrapTimeout(errors.New("deadline exceeded")),
			wantStatus:     http.StatusGatewayTimeout,
			wantRevoker:    1,
			wantAuditCount: 1,
			wantErr: func(t *testing.T, err error) {
				require.True(t, IsUpstreamError(err))
				var ue *UpstreamError
				require.ErrorAs(t, err, &ue)
				assert.Equal(t, http.StatusGatewayTimeout, ue.StatusCode)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			revoker := &fakeSessionRevoker{outcome: tt.outcome, err: tt.revokerErr}
			rec := &recordingAuditor{}
			svc := testRevokeService(revoker, rec)

			resp, err := svc.Revoke(operatorCtx("Op", "op@example.com"), RevokeInput{
				SessionID: tt.input,
				RequestID: "corr-" + tt.name,
			})

			assert.Equal(t, tt.wantRevoker, revoker.calls)
			assert.Len(t, rec.events, tt.wantAuditCount)

			if tt.wantErr != nil {
				require.Error(t, err)
				tt.wantErr(t, err)
				assert.Empty(t, resp.SessionID)
				return
			}

			require.NoError(t, err)
			require.True(t, tt.wantResponse)
			assert.Equal(t, sessionID.String(), resp.SessionID)
			assert.Equal(t, "revoked", resp.Status)
		})
	}
}

func TestRevoke_Never200OnRealFailure(t *testing.T) {
	sessionID := uuid.New()
	failures := []RevokeOutcome{
		{SessionID: sessionID.String(), DownstreamStatus: http.StatusServiceUnavailable, Outcome: RevokeResultUpstreamError},
		{SessionID: sessionID.String(), DownstreamStatus: http.StatusBadGateway, Outcome: RevokeResultUpstreamError},
	}

	for _, outcome := range failures {
		revoker := &fakeSessionRevoker{outcome: outcome}
		svc := testRevokeService(revoker, &recordingAuditor{})

		resp, err := svc.Revoke(context.Background(), RevokeInput{
			SessionID: sessionID.String(),
			RequestID: "corr-failure",
		})
		require.Error(t, err)
		assert.Empty(t, resp.SessionID)
		assert.NotEqual(t, http.StatusOK, revokeHTTPStatusFromError(err))
	}
}

func wrapTimeout(err error) error {
	return &timeoutError{err: err}
}

type timeoutError struct {
	err error
}

func (e *timeoutError) Error() string   { return e.err.Error() }
func (e *timeoutError) Timeout() bool   { return true }
func (e *timeoutError) Temporary() bool { return true }
func (e *timeoutError) Unwrap() error   { return e.err }

func revokeHTTPStatusFromError(err error) int {
	if err == nil {
		return http.StatusOK
	}
	var ve *ValidationError
	if errors.As(err, &ve) {
		return http.StatusBadRequest
	}
	var nfe *NotFoundError
	if errors.As(err, &nfe) {
		return http.StatusNotFound
	}
	var ue *UpstreamError
	if errors.As(err, &ue) {
		return ue.StatusCode
	}
	return http.StatusInternalServerError
}

// TestRevoke_AuditDownstreamStatus verifies that the audit event's downstream_status
// is 0 for pure transport failures (no HTTP response) and reflects the actual HTTP
// status code when a DownstreamError is returned (S4 fix).
func TestRevoke_AuditDownstreamStatus(t *testing.T) {
	sessionID := uuid.New()

	t.Run("transport_failure_records_zero_status", func(t *testing.T) {
		rec := &recordingAuditor{}
		svc := testRevokeService(&fakeSessionRevoker{err: wrapTimeout(errors.New("timeout"))}, rec)

		_, err := svc.Revoke(operatorCtx("Op", "op@example.com"), RevokeInput{SessionID: sessionID.String()})
		require.Error(t, err)
		require.Len(t, rec.events, 1)
		assert.Equal(t, "0", rec.events[0].Metadata["downstream_status"],
			"transport failure must not fabricate a downstream HTTP status")
	})

	t.Run("downstream_error_records_actual_status", func(t *testing.T) {
		rec := &recordingAuditor{}
		svc := testRevokeService(&fakeSessionRevoker{err: &DownstreamError{StatusCode: 422, Code: "unprocessable"}}, rec)

		_, err := svc.Revoke(operatorCtx("Op", "op@example.com"), RevokeInput{SessionID: sessionID.String()})
		require.Error(t, err)
		require.Len(t, rec.events, 1)
		assert.Equal(t, "422", rec.events[0].Metadata["downstream_status"],
			"DownstreamError must carry its actual HTTP status into the audit event")
	})
}

func TestMapRevokerTransportError(t *testing.T) {
	t.Run("deadline_exceeded", func(t *testing.T) {
		err := mapRevokerError(context.DeadlineExceeded)
		require.True(t, IsUpstreamError(err))
		var ue *UpstreamError
		require.ErrorAs(t, err, &ue)
		assert.Equal(t, http.StatusGatewayTimeout, ue.StatusCode)
	})

	t.Run("net_timeout", func(t *testing.T) {
		err := mapRevokerError(&net.OpError{Err: &timeoutError{err: errors.New("i/o timeout")}})
		require.True(t, IsUpstreamError(err))
		var ue *UpstreamError
		require.ErrorAs(t, err, &ue)
		assert.Equal(t, http.StatusGatewayTimeout, ue.StatusCode)
	})
}
