package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/internal/dashboard/domain"
	"github.com/bivas/agentkeeper/pkg/audit"
)

type mockClientAdminPort struct {
	listClientsFn func(ctx context.Context, q domain.ListClientsQuery) (domain.ClientListPage, error)
}

func (m *mockClientAdminPort) ListClients(ctx context.Context, q domain.ListClientsQuery) (domain.ClientListPage, error) {
	if m.listClientsFn != nil {
		return m.listClientsFn(ctx, q)
	}
	return domain.ClientListPage{}, nil
}

func (m *mockClientAdminPort) GetClientProfile(_ context.Context, _ string) (domain.ClientProfile, error) {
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

type mockSessionManagerPort struct{}

func (mockSessionManagerPort) ListAPIKeys(_ context.Context, _ string) ([]domain.ApiKeySummary, error) {
	return nil, nil
}

func (mockSessionManagerPort) CreateAPIKey(_ context.Context, _ string, _ *string) (domain.ApiKeyCreated, error) {
	return domain.ApiKeyCreated{}, nil
}

func (mockSessionManagerPort) RevokeAPIKey(_ context.Context, _ string) error {
	return nil
}

func (mockSessionManagerPort) CreateCredential(_ context.Context, _ string) (domain.CredentialCreated, error) {
	return domain.CredentialCreated{}, nil
}

func (mockSessionManagerPort) CountActiveSessions(_ context.Context, _ string) (int, bool, error) {
	return 0, false, nil
}

func (mockSessionManagerPort) RevokeClientSessions(_ context.Context, _ string) (domain.SessionsRevoked, error) {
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

	svc := NewUsersService(admin, mockSessionManagerPort{}, auditRec, UsersServiceConfig{})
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

	svc := NewUsersService(admin, mockSessionManagerPort{}, auditRec, UsersServiceConfig{})
	_, err := svc.ListClients(context.Background(), domain.ListClientsQuery{PageSize: 50})
	require.NoError(t, err)
	assert.Empty(t, auditRec.events, "read operations must not emit audit events")
}
