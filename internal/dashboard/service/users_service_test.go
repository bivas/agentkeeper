package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/internal/dashboard/domain"
	"github.com/bivas/agentkeeper/internal/dashboard/upstream"
	"github.com/bivas/agentkeeper/pkg/audit"
)

type mockClientAdminPort struct {
	listClientsFn      func(ctx context.Context, q domain.ListClientsQuery) (domain.ClientListPage, error)
	getClientProfileFn func(ctx context.Context, clientID string) (domain.ClientProfile, error)
}

func (m *mockClientAdminPort) ListClients(ctx context.Context, q domain.ListClientsQuery) (domain.ClientListPage, error) {
	if m.listClientsFn != nil {
		return m.listClientsFn(ctx, q)
	}
	return domain.ClientListPage{}, nil
}

func (m *mockClientAdminPort) GetClientProfile(ctx context.Context, clientID string) (domain.ClientProfile, error) {
	if m.getClientProfileFn != nil {
		return m.getClientProfileFn(ctx, clientID)
	}
	return domain.ClientProfile{}, nil
}

func (m *mockClientAdminPort) CreateClient(_ context.Context, _ string, _ map[string]string) (domain.ClientCreated, error) {
	return domain.ClientCreated{}, nil
}

func (m *mockClientAdminPort) DeleteClient(_ context.Context, _ string) error {
	return nil
}

func (m *mockClientAdminPort) AssignRole(_ context.Context, _, _, _ string) (domain.RoleAssignment, error) {
	return domain.RoleAssignment{}, nil
}

func (m *mockClientAdminPort) RevokeRole(_ context.Context, _, _ string) error {
	return nil
}

func (m *mockClientAdminPort) GrantPathRule(_ context.Context, _, _, _ string) (domain.PathRuleCreated, error) {
	return domain.PathRuleCreated{}, nil
}

func (m *mockClientAdminPort) RevokePathRule(_ context.Context, _, _ string) error {
	return nil
}

type mockSessionManagerPort struct {
	listAPIKeysFn         func(ctx context.Context, clientID string) ([]domain.ApiKeySummary, error)
	countActiveSessionsFn func(ctx context.Context, clientID string) (int, bool, error)
}

func (m *mockSessionManagerPort) ListAPIKeys(ctx context.Context, clientID string) ([]domain.ApiKeySummary, error) {
	if m.listAPIKeysFn != nil {
		return m.listAPIKeysFn(ctx, clientID)
	}
	return nil, nil
}

func (m *mockSessionManagerPort) CreateAPIKey(_ context.Context, _ string, _ *string) (domain.ApiKeyCreated, error) {
	return domain.ApiKeyCreated{}, nil
}

func (m *mockSessionManagerPort) RevokeAPIKey(_ context.Context, _ string) error {
	return nil
}

func (m *mockSessionManagerPort) CreateCredential(_ context.Context, _ string) (domain.CredentialCreated, error) {
	return domain.CredentialCreated{}, nil
}

func (m *mockSessionManagerPort) CountActiveSessions(ctx context.Context, clientID string) (int, bool, error) {
	if m.countActiveSessionsFn != nil {
		return m.countActiveSessionsFn(ctx, clientID)
	}
	return 0, false, nil
}

func (m *mockSessionManagerPort) RevokeClientSessions(_ context.Context, _ string) (domain.SessionsRevoked, error) {
	return domain.SessionsRevoked{}, nil
}

type recordingAuditEmitter struct {
	events []audit.Event
}

func (r *recordingAuditEmitter) Emit(_ context.Context, event audit.Event) {
	r.events = append(r.events, event)
}

func TestListClients_ProjectsSummaryFields(t *testing.T) {
	admin := &mockClientAdminPort{
		listClientsFn: func(_ context.Context, q domain.ListClientsQuery) (domain.ClientListPage, error) {
			assert.Equal(t, 25, q.PageSize)
			assert.Equal(t, "active", q.Statuses[0])
			return domain.ClientListPage{
				Clients: []domain.ClientSummary{
					{
						ID:          "11111111-1111-1111-1111-111111111111",
						DisplayName: "acme",
						Status:      "active",
						CreatedAt:   "2026-06-22T10:00:00Z",
						UpdatedAt:   "2026-06-22T11:00:00Z",
					},
				},
				NextCursor: "next-page",
			}, nil
		},
	}
	auditRec := &recordingAuditEmitter{}

	svc := NewUsersService(admin, &mockSessionManagerPort{}, auditRec, UsersServiceConfig{})
	page, err := svc.ListClients(context.Background(), domain.ListClientsQuery{
		PageSize: 25,
		Statuses: []string{"active"},
	})
	require.NoError(t, err)
	require.Len(t, page.Clients, 1)
	assert.Equal(t, "11111111-1111-1111-1111-111111111111", page.Clients[0].ID)
	assert.Equal(t, "acme", page.Clients[0].DisplayName)
	assert.Equal(t, "active", page.Clients[0].Status)
	assert.Equal(t, "2026-06-22T10:00:00Z", page.Clients[0].CreatedAt)
	assert.Equal(t, "2026-06-22T11:00:00Z", page.Clients[0].UpdatedAt)
	assert.Equal(t, "next-page", page.NextCursor)
}

func TestListClients_DoesNotEmitAudit(t *testing.T) {
	admin := &mockClientAdminPort{
		listClientsFn: func(_ context.Context, _ domain.ListClientsQuery) (domain.ClientListPage, error) {
			return domain.ClientListPage{Clients: []domain.ClientSummary{}}, nil
		},
	}
	auditRec := &recordingAuditEmitter{}

	svc := NewUsersService(admin, &mockSessionManagerPort{}, auditRec, UsersServiceConfig{})
	_, err := svc.ListClients(context.Background(), domain.ListClientsQuery{PageSize: 50})
	require.NoError(t, err)
	assert.Empty(t, auditRec.events, "read operations must not emit audit events")
}

const testDetailClientID = "11111111-1111-1111-1111-111111111111"

func TestGetClientDetail_AllFivePartsSuccess(t *testing.T) {
	admin := &mockClientAdminPort{
		getClientProfileFn: func(_ context.Context, clientID string) (domain.ClientProfile, error) {
			assert.Equal(t, testDetailClientID, clientID)
			return domain.ClientProfile{
				Client: domain.ClientCore{
					ID:          testDetailClientID,
					DisplayName: "acme",
					Status:      "active",
					CreatedAt:   "2026-06-22T10:00:00Z",
					UpdatedAt:   "2026-06-22T11:00:00Z",
				},
				Roles: []domain.RoleRef{{ID: "role-1", Name: "admin", CreatedAt: "2026-06-01T10:00:00Z"}},
				PathRules: []domain.PathRule{{
					ID: "rule-1", ClientID: testDetailClientID, Pattern: "secret/*",
					PatternType: "glob", Effect: "allow", CreatedAt: "2026-06-02T10:00:00Z",
				}},
			}, nil
		},
	}
	session := &mockSessionManagerPort{
		listAPIKeysFn: func(_ context.Context, clientID string) ([]domain.ApiKeySummary, error) {
			assert.Equal(t, testDetailClientID, clientID)
			return []domain.ApiKeySummary{{
				ID: testDetailClientID, ClientID: testDetailClientID, KeyPrefix: "ak_live_abc",
				Status: "active", CreatedAt: "2026-06-22T10:00:00Z",
			}}, nil
		},
		countActiveSessionsFn: func(_ context.Context, clientID string) (int, bool, error) {
			assert.Equal(t, testDetailClientID, clientID)
			return 3, false, nil
		},
	}
	auditRec := &recordingAuditEmitter{}

	svc := NewUsersService(admin, session, auditRec, UsersServiceConfig{})
	detail, err := svc.GetClientDetail(context.Background(), testDetailClientID)
	require.NoError(t, err)
	assert.Equal(t, "acme", detail.Client.DisplayName)
	require.Len(t, detail.Roles, 1)
	require.Len(t, detail.PathRules, 1)
	require.Len(t, detail.ApiKeys, 1)
	assert.Equal(t, 3, detail.ActiveSessionCount)
	assert.False(t, detail.ActiveSessionCountCapped)
	assert.Empty(t, auditRec.events)
}

func TestGetClientDetail_EmptyCollectionsAndZeroSessions(t *testing.T) {
	admin := &mockClientAdminPort{
		getClientProfileFn: func(_ context.Context, _ string) (domain.ClientProfile, error) {
			return domain.ClientProfile{
				Client: domain.ClientCore{
					ID: testDetailClientID, DisplayName: "bare", Status: "active",
					CreatedAt: "2026-06-22T10:00:00Z", UpdatedAt: "2026-06-22T10:00:00Z",
				},
				Roles:     []domain.RoleRef{},
				PathRules: []domain.PathRule{},
			}, nil
		},
	}
	session := &mockSessionManagerPort{
		listAPIKeysFn: func(_ context.Context, _ string) ([]domain.ApiKeySummary, error) {
			return []domain.ApiKeySummary{}, nil
		},
		countActiveSessionsFn: func(_ context.Context, _ string) (int, bool, error) {
			return 0, false, nil
		},
	}
	auditRec := &recordingAuditEmitter{}

	svc := NewUsersService(admin, session, auditRec, UsersServiceConfig{})
	detail, err := svc.GetClientDetail(context.Background(), testDetailClientID)
	require.NoError(t, err)
	assert.Empty(t, detail.Roles)
	assert.Empty(t, detail.PathRules)
	assert.Empty(t, detail.ApiKeys)
	assert.Equal(t, 0, detail.ActiveSessionCount)
	assert.False(t, detail.ActiveSessionCountCapped)
	assert.Empty(t, auditRec.events)
}

func TestGetClientDetail_FailClosedOnSubFetchError(t *testing.T) {
	tests := []struct {
		name    string
		admin   *mockClientAdminPort
		session *mockSessionManagerPort
	}{
		{
			name: "profile error",
			admin: &mockClientAdminPort{
				getClientProfileFn: func(_ context.Context, _ string) (domain.ClientProfile, error) {
					return domain.ClientProfile{}, upstream.ErrUpstreamNotFound
				},
			},
			session: &mockSessionManagerPort{},
		},
		{
			name:  "api keys error",
			admin: &mockClientAdminPort{},
			session: &mockSessionManagerPort{
				listAPIKeysFn: func(_ context.Context, _ string) ([]domain.ApiKeySummary, error) {
					return nil, upstream.ErrUpstreamUnavailable
				},
			},
		},
		{
			name:  "session count error",
			admin: &mockClientAdminPort{},
			session: &mockSessionManagerPort{
				countActiveSessionsFn: func(_ context.Context, _ string) (int, bool, error) {
					return 0, false, upstream.ErrUpstreamRejected
				},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc := NewUsersService(tc.admin, tc.session, &recordingAuditEmitter{}, UsersServiceConfig{})
			_, err := svc.GetClientDetail(context.Background(), testDetailClientID)
			require.Error(t, err)
		})
	}
}

func TestGetClientDetail_PropagatesActiveSessionCountCapped(t *testing.T) {
	admin := &mockClientAdminPort{}
	session := &mockSessionManagerPort{
		countActiveSessionsFn: func(_ context.Context, _ string) (int, bool, error) {
			return 42, true, nil
		},
	}

	svc := NewUsersService(admin, session, &recordingAuditEmitter{}, UsersServiceConfig{})
	detail, err := svc.GetClientDetail(context.Background(), testDetailClientID)
	require.NoError(t, err)
	assert.Equal(t, 42, detail.ActiveSessionCount)
	assert.True(t, detail.ActiveSessionCountCapped)
}

func TestGetClientDetail_DoesNotEmitAudit(t *testing.T) {
	auditRec := &recordingAuditEmitter{}
	svc := NewUsersService(&mockClientAdminPort{}, &mockSessionManagerPort{}, auditRec, UsersServiceConfig{})
	_, err := svc.GetClientDetail(context.Background(), testDetailClientID)
	require.NoError(t, err)
	assert.Empty(t, auditRec.events)
}
