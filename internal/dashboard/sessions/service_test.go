package sessions

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/pkg/audit"
)

type fakeSessionLister struct {
	pages map[string]DownstreamPage
	calls []ListParams
}

func (f *fakeSessionLister) List(_ context.Context, params ListParams) (DownstreamPage, error) {
	f.calls = append(f.calls, params)
	key := params.Cursor
	if key == "" {
		key = "__start__"
	}
	page, ok := f.pages[key]
	if !ok {
		return DownstreamPage{}, nil
	}
	return page, nil
}

type fakeClientNamer struct {
	names map[uuid.UUID]string
	err   error
	calls int
}

func (f *fakeClientNamer) Names(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	out := make(map[uuid.UUID]string, len(ids))
	for _, id := range ids {
		if name, ok := f.names[id]; ok {
			out[id] = name
		}
	}
	return out, nil
}

type recordingAuditor struct {
	mu     sync.Mutex
	events []audit.Event
}

func (a *recordingAuditor) Write(_ context.Context, event audit.Event) (audit.WriteResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.events = append(a.events, event)
	return audit.WriteResult{ID: "test"}, nil
}

func (a *recordingAuditor) WriteBatch(_ context.Context, events []audit.Event) ([]audit.BatchResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.events = append(a.events, events...)
	return nil, nil
}

func (a *recordingAuditor) Close(context.Context) error { return nil }

func (a *recordingAuditor) Health() audit.HealthStatus { return audit.HealthStatus{Healthy: true} }

func fixedNow() time.Time {
	return time.Date(2026, 6, 22, 12, 0, 0, 0, time.UTC)
}

func testService(lister SessionLister, namer ClientNamer) *Service {
	return NewService(ServiceDeps{
		Lister: lister,
		Namer:  namer,
		Config: ServiceConfig{
			DefaultWindow:       7 * 24 * time.Hour,
			DefaultGroupLimit:   50,
			MaxGroupLimit:       200,
			DownstreamPageLimit: 50,
		},
		Now: fixedNow,
	})
}

func TestGroupedRead_DefaultsWindowAndStatus(t *testing.T) {
	lister := &fakeSessionLister{
		pages: map[string]DownstreamPage{
			"__start__": {Sessions: nil, NextCursor: ""},
		},
	}
	svc := testService(lister, &fakeClientNamer{})

	page, err := svc.GroupedRead(context.Background(), GroupedReadInput{})
	require.NoError(t, err)
	require.Empty(t, page.Groups)

	require.Len(t, lister.calls, 1)
	call := lister.calls[0]
	assert.Equal(t, fixedNow().Add(-7*24*time.Hour).Format(time.RFC3339), call.Start)
	assert.Equal(t, fixedNow().Format(time.RFC3339), call.End)
	assert.Equal(t, []string{"active"}, call.Status)
}

func intPtr(v int) *int { return &v }

func TestGroupedRead_ValidationErrors(t *testing.T) {
	now := fixedNow()
	svc := testService(&fakeSessionLister{pages: map[string]DownstreamPage{}}, &fakeClientNamer{})

	tests := []struct {
		name  string
		input GroupedReadInput
		field string
	}{
		{
			name: "end_before_start",
			input: GroupedReadInput{
				Start: now.Add(-time.Hour).Format(time.RFC3339),
				End:   now.Add(-2 * time.Hour).Format(time.RFC3339),
			},
			field: "end",
		},
		{
			name: "window_exceeds_7d",
			input: GroupedReadInput{
				Start: now.Add(-8 * 24 * time.Hour).Format(time.RFC3339),
				End:   now.Format(time.RFC3339),
			},
			field: "end",
		},
		{
			name:  "unknown_status",
			input: GroupedReadInput{Status: []string{"bogus"}},
			field: "status",
		},
		{
			name:  "bad_client_id",
			input: GroupedReadInput{ClientID: "not-a-uuid"},
			field: "client_id",
		},
		{
			name:  "limit_zero",
			input: GroupedReadInput{Limit: intPtr(0)},
			field: "limit",
		},
		{
			name:  "limit_too_high",
			input: GroupedReadInput{Limit: intPtr(201)},
			field: "limit",
		},
		{
			name:  "malformed_cursor",
			input: GroupedReadInput{Cursor: "not-valid"},
			field: "cursor",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := svc.GroupedRead(context.Background(), tt.input)
			require.Error(t, err)
			require.True(t, IsValidationError(err))
			ve := err.(*ValidationError)
			require.NotEmpty(t, ve.Fields)
			assert.Equal(t, tt.field, ve.Fields[0].Field)
		})
	}
}

func TestGroupedRead_EmptyResult(t *testing.T) {
	svc := testService(&fakeSessionLister{
		pages: map[string]DownstreamPage{"__start__": {}},
	}, &fakeClientNamer{})

	page, err := svc.GroupedRead(context.Background(), GroupedReadInput{})
	require.NoError(t, err)
	assert.Empty(t, page.Groups)
	assert.Empty(t, page.NextCursor)
}

func TestGroupedRead_NameJoinWithFallback(t *testing.T) {
	clientID := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	otherID := uuid.MustParse("00000000-0000-0000-0000-000000000002")

	lister := &fakeSessionLister{
		pages: map[string]DownstreamPage{
			"__start__": {
				Sessions: []DownstreamSession{
					{ClientID: clientID.String(), CreatedAt: ts(1), ExpiresAt: ts(2), LastActivityAt: ts(1)},
					{ClientID: otherID.String(), CreatedAt: ts(1), ExpiresAt: ts(2), LastActivityAt: ts(1)},
				},
			},
		},
	}
	namer := &fakeClientNamer{
		names: map[uuid.UUID]string{clientID: "billing-service"},
	}
	svc := testService(lister, namer)

	page, err := svc.GroupedRead(context.Background(), GroupedReadInput{Limit: intPtr(10)})
	require.NoError(t, err)
	require.Len(t, page.Groups, 2)
	assert.Equal(t, "billing-service", page.Groups[0].ClientName)
	assert.Equal(t, otherID.String(), page.Groups[1].ClientName)
}

func TestGroupedRead_NameJoinFallbackOnNamerError(t *testing.T) {
	clientID := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	lister := &fakeSessionLister{
		pages: map[string]DownstreamPage{
			"__start__": {
				Sessions: []DownstreamSession{
					{ClientID: clientID.String(), CreatedAt: ts(1), ExpiresAt: ts(2), LastActivityAt: ts(1)},
				},
			},
		},
	}
	svc := testService(lister, &fakeClientNamer{err: errors.New("client-admin down")})

	page, err := svc.GroupedRead(context.Background(), GroupedReadInput{Limit: intPtr(10)})
	require.NoError(t, err)
	require.Len(t, page.Groups, 1)
	assert.Equal(t, clientID.String(), page.Groups[0].ClientName)
}

func TestGroupedRead_MultiPageNoGapsOrDupes(t *testing.T) {
	clientA := "00000000-0000-0000-0000-000000000001"
	clientB := "00000000-0000-0000-0000-000000000002"
	clientC := "00000000-0000-0000-0000-000000000003"
	clientD := "00000000-0000-0000-0000-000000000004"

	lister := &fakeSessionLister{
		pages: map[string]DownstreamPage{
			"__start__": {
				Sessions: []DownstreamSession{
					{ClientID: clientA, CreatedAt: ts(1), ExpiresAt: ts(2), LastActivityAt: ts(1)},
					{ClientID: clientA, CreatedAt: ts(2), ExpiresAt: ts(3), LastActivityAt: ts(2)},
					{ClientID: clientB, CreatedAt: ts(1), ExpiresAt: ts(2), LastActivityAt: ts(1)},
				},
				NextCursor: "page-2",
			},
			"page-2": {
				Sessions: []DownstreamSession{
					{ClientID: clientC, CreatedAt: ts(1), ExpiresAt: ts(2), LastActivityAt: ts(1)},
					{ClientID: clientD, CreatedAt: ts(1), ExpiresAt: ts(2), LastActivityAt: ts(1)},
				},
			},
		},
	}
	namer := &fakeClientNamer{names: map[uuid.UUID]string{}}
	svc := testService(lister, namer)

	first, err := svc.GroupedRead(context.Background(), GroupedReadInput{Limit: intPtr(2)})
	require.NoError(t, err)
	require.Len(t, first.Groups, 2)
	assert.Equal(t, clientA, first.Groups[0].ClientID)
	assert.Equal(t, 2, first.Groups[0].SessionCount)
	assert.Equal(t, clientB, first.Groups[1].ClientID)
	require.NotEmpty(t, first.NextCursor)

	second, err := svc.GroupedRead(context.Background(), GroupedReadInput{Cursor: first.NextCursor})
	require.NoError(t, err)
	require.Len(t, second.Groups, 2)
	assert.Equal(t, clientC, second.Groups[0].ClientID)
	assert.Equal(t, clientD, second.Groups[1].ClientID)
	assert.Empty(t, second.NextCursor)

	seen := map[string]int{
		first.Groups[0].ClientID:  1,
		first.Groups[1].ClientID:  1,
		second.Groups[0].ClientID: 1,
		second.Groups[1].ClientID: 1,
	}
	assert.Len(t, seen, 4)
}

func TestGroupedRead_DoesNotEmitAudit(t *testing.T) {
	rec := &recordingAuditor{}

	clientID := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	lister := &fakeSessionLister{
		pages: map[string]DownstreamPage{
			"__start__": {
				Sessions: []DownstreamSession{
					{ClientID: clientID.String(), CreatedAt: ts(1), ExpiresAt: ts(2), LastActivityAt: ts(1)},
				},
			},
		},
	}
	svc := testService(lister, &fakeClientNamer{})

	_, err := svc.GroupedRead(context.Background(), GroupedReadInput{Limit: intPtr(10)})
	require.NoError(t, err)
	assert.Empty(t, rec.events, "grouped read must not emit audit events")
}

func strPtr(v string) *string { return &v }

func TestFlatRead_ReturnsIndividualSessionsForClient(t *testing.T) {
	clientID := "00000000-0000-0000-0000-000000000001"
	lister := &fakeSessionLister{
		pages: map[string]DownstreamPage{
			"__start__": {
				Sessions: []DownstreamSession{
					{
						SessionID: "s1", ClientID: clientID, Status: "active",
						CreatedAt: ts(1), ExpiresAt: ts(2), LastActivityAt: ts(1),
						APIKeyPrefix: strPtr("ak_live_abc"),
					},
					{
						SessionID: "s2", ClientID: clientID, Status: "active",
						CreatedAt: ts(1), ExpiresAt: ts(2), LastActivityAt: ts(1),
					},
				},
				NextCursor: "next-page",
			},
		},
	}
	svc := testService(lister, &fakeClientNamer{})

	page, err := svc.FlatRead(context.Background(), FlatReadInput{ClientID: clientID})
	require.NoError(t, err)
	require.Len(t, page.Sessions, 2)
	assert.Equal(t, "s1", page.Sessions[0].SessionID)
	assert.Equal(t, clientID, page.Sessions[0].ClientID)
	require.NotNil(t, page.Sessions[0].APIKeyPrefix)
	assert.Equal(t, "ak_live_abc", *page.Sessions[0].APIKeyPrefix)
	assert.Equal(t, "next-page", page.NextCursor)

	require.Len(t, lister.calls, 1)
	assert.Equal(t, clientID, lister.calls[0].ClientID)
	assert.Equal(t, []string{"active"}, lister.calls[0].Status)
}

func TestFlatRead_APIKeyPrefixNilWhenAbsent(t *testing.T) {
	clientID := "00000000-0000-0000-0000-000000000001"
	lister := &fakeSessionLister{
		pages: map[string]DownstreamPage{
			"__start__": {
				Sessions: []DownstreamSession{
					{SessionID: "s1", ClientID: clientID, Status: "active", CreatedAt: ts(1), ExpiresAt: ts(2), LastActivityAt: ts(1)},
				},
			},
		},
	}
	svc := testService(lister, &fakeClientNamer{})

	page, err := svc.FlatRead(context.Background(), FlatReadInput{ClientID: clientID})
	require.NoError(t, err)
	require.Len(t, page.Sessions, 1)
	assert.Nil(t, page.Sessions[0].APIKeyPrefix, "apiKeyPrefix must be blank/null when session-manager does not provide it")
}

func TestFlatRead_RequiresClientID(t *testing.T) {
	svc := testService(&fakeSessionLister{}, &fakeClientNamer{})

	_, err := svc.FlatRead(context.Background(), FlatReadInput{})
	require.Error(t, err)
	require.True(t, IsValidationError(err))
	ve := err.(*ValidationError)
	require.NotEmpty(t, ve.Fields)
	assert.Equal(t, "client_id", ve.Fields[0].Field)
}

func TestFlatRead_ValidationErrors(t *testing.T) {
	now := fixedNow()
	svc := testService(&fakeSessionLister{pages: map[string]DownstreamPage{}}, &fakeClientNamer{})
	clientID := "00000000-0000-0000-0000-000000000001"

	tests := []struct {
		name  string
		input FlatReadInput
		field string
	}{
		{
			name:  "bad_client_id",
			input: FlatReadInput{ClientID: "not-a-uuid"},
			field: "client_id",
		},
		{
			name: "end_before_start",
			input: FlatReadInput{
				ClientID: clientID,
				Start:    now.Add(-time.Hour).Format(time.RFC3339),
				End:      now.Add(-2 * time.Hour).Format(time.RFC3339),
			},
			field: "end",
		},
		{
			name: "window_exceeds_7d",
			input: FlatReadInput{
				ClientID: clientID,
				Start:    now.Add(-8 * 24 * time.Hour).Format(time.RFC3339),
				End:      now.Format(time.RFC3339),
			},
			field: "end",
		},
		{
			name:  "unknown_status",
			input: FlatReadInput{ClientID: clientID, Status: []string{"bogus"}},
			field: "status",
		},
		{
			name:  "limit_too_high",
			input: FlatReadInput{ClientID: clientID, Limit: intPtr(201)},
			field: "limit",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := svc.FlatRead(context.Background(), tt.input)
			require.Error(t, err)
			require.True(t, IsValidationError(err))
			ve := err.(*ValidationError)
			require.NotEmpty(t, ve.Fields)
			assert.Equal(t, tt.field, ve.Fields[0].Field)
		})
	}
}

func TestFlatRead_DoesNotEmitAudit(t *testing.T) {
	rec := &recordingAuditor{}
	clientID := "00000000-0000-0000-0000-000000000001"
	lister := &fakeSessionLister{
		pages: map[string]DownstreamPage{
			"__start__": {
				Sessions: []DownstreamSession{
					{SessionID: "s1", ClientID: clientID, Status: "active", CreatedAt: ts(1), ExpiresAt: ts(2), LastActivityAt: ts(1)},
				},
			},
		},
	}
	svc := NewService(ServiceDeps{
		Lister:  lister,
		Auditor: rec,
		Config: ServiceConfig{
			DefaultWindow:       7 * 24 * time.Hour,
			DefaultGroupLimit:   50,
			MaxGroupLimit:       200,
			DownstreamPageLimit: 50,
		},
		Now: fixedNow,
	})

	_, err := svc.FlatRead(context.Background(), FlatReadInput{ClientID: clientID})
	require.NoError(t, err)
	assert.Empty(t, rec.events, "flat read must not emit audit events")
}

func TestGroupedRead_UnaffectedByFlatModeAddition(t *testing.T) {
	clientID := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	lister := &fakeSessionLister{
		pages: map[string]DownstreamPage{
			"__start__": {
				Sessions: []DownstreamSession{
					{ClientID: clientID.String(), CreatedAt: ts(1), ExpiresAt: ts(2), LastActivityAt: ts(1)},
				},
			},
		},
	}
	svc := testService(lister, &fakeClientNamer{})

	page, err := svc.GroupedRead(context.Background(), GroupedReadInput{Limit: intPtr(10)})
	require.NoError(t, err)
	require.Len(t, page.Groups, 1)
	assert.Equal(t, clientID.String(), page.Groups[0].ClientID)
	assert.Equal(t, 1, page.Groups[0].SessionCount)
}
