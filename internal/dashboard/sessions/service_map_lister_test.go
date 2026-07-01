package sessions

import (
	"context"
	"errors"
	"net"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMapListerError(t *testing.T) {
	t.Run("passes_validation_error", func(t *testing.T) {
		in := NewValidationError(FieldError{Field: "start", Message: "bad"})
		out := mapListerError(in)
		assert.Same(t, in, out)
	})

	t.Run("passes_upstream_error", func(t *testing.T) {
		in := &UpstreamError{Code: "gateway_timeout", StatusCode: http.StatusGatewayTimeout}
		out := mapListerError(in)
		assert.Same(t, in, out)
	})

	t.Run("maps_downstream_error", func(t *testing.T) {
		out := mapListerError(&DownstreamError{StatusCode: 422, Code: "validation_failed"})
		require.True(t, IsUpstreamError(out))
		var ue *UpstreamError
		require.ErrorAs(t, out, &ue)
		assert.Equal(t, "validation_failed", ue.Code)
		assert.Equal(t, http.StatusBadGateway, ue.StatusCode)
	})

	t.Run("maps_transport_deadline", func(t *testing.T) {
		out := mapListerError(errors.Join(ErrDownstreamTransport, context.DeadlineExceeded))
		require.True(t, IsUpstreamError(out))
		var ue *UpstreamError
		require.ErrorAs(t, out, &ue)
		assert.Equal(t, http.StatusGatewayTimeout, ue.StatusCode)
	})

	t.Run("maps_transport_net_timeout", func(t *testing.T) {
		out := mapListerError(errors.Join(ErrDownstreamTransport, &net.OpError{Err: &timeoutError{err: errors.New("timeout")}}))
		require.True(t, IsUpstreamError(out))
		var ue *UpstreamError
		require.ErrorAs(t, out, &ue)
		assert.Equal(t, http.StatusGatewayTimeout, ue.StatusCode)
	})

	t.Run("maps_transport_generic", func(t *testing.T) {
		out := mapListerError(ErrDownstreamTransport)
		require.True(t, IsUpstreamError(out))
		var ue *UpstreamError
		require.ErrorAs(t, out, &ue)
		assert.Equal(t, http.StatusBadGateway, ue.StatusCode)
	})

	t.Run("maps_unknown_error", func(t *testing.T) {
		out := mapListerError(errors.New("boom"))
		require.True(t, IsUpstreamError(out))
	})
}

func TestFlatRead_InvalidRFC3339AndLimitZero(t *testing.T) {
	svc := testService(&fakeSessionLister{pages: map[string]DownstreamPage{}}, &fakeClientNamer{})
	clientID := "00000000-0000-0000-0000-000000000001"

	_, err := svc.FlatRead(context.Background(), FlatReadInput{ClientID: clientID, Start: "not-rfc3339"})
	require.True(t, IsValidationError(err))

	_, err = svc.FlatRead(context.Background(), FlatReadInput{ClientID: clientID, End: "not-rfc3339"})
	require.True(t, IsValidationError(err))

	_, err = svc.FlatRead(context.Background(), FlatReadInput{ClientID: clientID, Limit: intPtr(0)})
	require.True(t, IsValidationError(err))
}

func TestGroupedRead_InvalidStartRFC3339(t *testing.T) {
	svc := testService(&fakeSessionLister{pages: map[string]DownstreamPage{}}, &fakeClientNamer{})
	_, err := svc.GroupedRead(context.Background(), GroupedReadInput{Start: "bad-timestamp"})
	require.True(t, IsValidationError(err))
}

func TestGroupedRead_ListerUpstreamError(t *testing.T) {
	lister := &errorSessionLister{err: &DownstreamError{StatusCode: 503, Code: "unavailable"}}
	svc := testService(lister, &fakeClientNamer{})
	_, err := svc.GroupedRead(context.Background(), GroupedReadInput{})
	require.True(t, IsUpstreamError(err))
}

type errorSessionLister struct {
	err error
}

func (e *errorSessionLister) List(context.Context, ListParams) (DownstreamPage, error) {
	return DownstreamPage{}, e.err
}

func TestFlatRead_ListerUpstreamError(t *testing.T) {
	lister := &errorSessionLister{err: ErrDownstreamTransport}
	svc := testService(lister, &fakeClientNamer{})
	clientID := "00000000-0000-0000-0000-000000000001"
	_, err := svc.FlatRead(context.Background(), FlatReadInput{ClientID: clientID})
	require.True(t, IsUpstreamError(err))
}

func TestAttachNames_NilNamerFallsBack(t *testing.T) {
	svc := NewService(ServiceDeps{
		Lister: &fakeSessionLister{pages: map[string]DownstreamPage{}},
		Config: ServiceConfig{DefaultGroupLimit: 50, MaxGroupLimit: 200, DownstreamPageLimit: 50},
		Now:    fixedNow,
	})
	page, err := svc.attachNames(context.Background(), GroupedSessionsPage{
		Groups: []ClientSessionGroup{{ClientID: "00000000-0000-0000-0000-000000000001"}},
	})
	require.NoError(t, err)
	assert.Equal(t, "00000000-0000-0000-0000-000000000001", page.Groups[0].ClientName)
}

func TestMapRevokeOutcomeError_GatewayTimeout(t *testing.T) {
	err := mapRevokeOutcomeError(RevokeOutcome{DownstreamStatus: http.StatusGatewayTimeout})
	require.True(t, IsUpstreamError(err))
	var ue *UpstreamError
	require.ErrorAs(t, err, &ue)
	assert.Equal(t, http.StatusGatewayTimeout, ue.StatusCode)
	assert.Equal(t, "gateway_timeout", ue.Code)
}

func TestUpstreamErrorCode(t *testing.T) {
	assert.Equal(t, "gateway_timeout", upstreamErrorCode(http.StatusGatewayTimeout))
	assert.Equal(t, "upstream_error", upstreamErrorCode(http.StatusBadGateway))
}
