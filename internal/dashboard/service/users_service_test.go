package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	traceNoop "go.opentelemetry.io/otel/trace/noop"

	"github.com/bivas/agentkeeper/internal/dashboard/domain"
	"github.com/bivas/agentkeeper/internal/dashboard/upstream"
	"github.com/bivas/agentkeeper/pkg/audit"
	"github.com/bivas/agentkeeper/pkg/operator"
)

type mockClientAdminPort struct {
	listClientsFn      func(ctx context.Context, q domain.ListClientsQuery) (domain.ClientListPage, error)
	getClientProfileFn func(ctx context.Context, clientID string) (domain.ClientProfile, error)
	createClientFn     func(ctx context.Context, displayName string, metadata map[string]string) (domain.ClientCreated, error)
	deleteClientFn     func(ctx context.Context, clientID string) error
	assignRoleFn       func(ctx context.Context, clientID, roleID, assignedBy string) (domain.RoleAssignment, error)
	revokeRoleFn       func(ctx context.Context, clientID, roleID string) error
	grantPathRuleFn    func(ctx context.Context, clientID, pattern, createdBy string) (domain.PathRuleCreated, error)
	revokePathRuleFn   func(ctx context.Context, clientID, ruleID string) error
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

func (m *mockClientAdminPort) CreateClient(ctx context.Context, displayName string, metadata map[string]string) (domain.ClientCreated, error) {
	if m.createClientFn != nil {
		return m.createClientFn(ctx, displayName, metadata)
	}
	return domain.ClientCreated{}, nil
}

func (m *mockClientAdminPort) DeleteClient(ctx context.Context, clientID string) error {
	if m.deleteClientFn != nil {
		return m.deleteClientFn(ctx, clientID)
	}
	return nil
}

func (m *mockClientAdminPort) AssignRole(ctx context.Context, clientID, roleID, assignedBy string) (domain.RoleAssignment, error) {
	if m.assignRoleFn != nil {
		return m.assignRoleFn(ctx, clientID, roleID, assignedBy)
	}
	return domain.RoleAssignment{}, nil
}

func (m *mockClientAdminPort) RevokeRole(ctx context.Context, clientID, roleID string) error {
	if m.revokeRoleFn != nil {
		return m.revokeRoleFn(ctx, clientID, roleID)
	}
	return nil
}

func (m *mockClientAdminPort) GrantPathRule(ctx context.Context, clientID, pattern, createdBy string) (domain.PathRuleCreated, error) {
	if m.grantPathRuleFn != nil {
		return m.grantPathRuleFn(ctx, clientID, pattern, createdBy)
	}
	return domain.PathRuleCreated{}, nil
}

func (m *mockClientAdminPort) RevokePathRule(ctx context.Context, clientID, ruleID string) error {
	if m.revokePathRuleFn != nil {
		return m.revokePathRuleFn(ctx, clientID, ruleID)
	}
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

func TestCreateClient_EmitsPairedAuditOnSuccess(t *testing.T) {
	exporter := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	otel.SetTracerProvider(tp)
	t.Cleanup(func() { otel.SetTracerProvider(traceNoop.NewTracerProvider()) })

	const (
		displayName = "acme"
		clientID    = "22222222-2222-2222-2222-222222222222"
	)
	admin := &mockClientAdminPort{
		createClientFn: func(_ context.Context, name string, metadata map[string]string) (domain.ClientCreated, error) {
			assert.Equal(t, displayName, name)
			assert.Equal(t, map[string]string{"team": "payments"}, metadata)
			return domain.ClientCreated{
				ID:          clientID,
				DisplayName: displayName,
				Status:      "active",
				CreatedAt:   "2026-06-22T10:00:00Z",
				UpdatedAt:   "2026-06-22T11:00:00Z",
			}, nil
		},
	}
	auditRec := &recordingAuditEmitter{}

	ctx := operator.WithIdentity(context.Background(), operator.Identity{
		Name:  "Alice Operator",
		Email: "alice@example.com",
	})
	ctx, span := tp.Tracer("test").Start(ctx, "create")
	defer span.End()
	traceID := span.SpanContext().TraceID().String()

	svc := NewUsersService(admin, &mockSessionManagerPort{}, auditRec, UsersServiceConfig{})
	created, err := svc.CreateClient(ctx, displayName, map[string]string{"team": "payments"})
	require.NoError(t, err)
	assert.Equal(t, clientID, created.ID)
	require.Len(t, auditRec.events, 1)
	evt := auditRec.events[0]
	assert.Equal(t, domain.ActionClientCreate, evt.Action)
	assert.Equal(t, traceID, evt.CorrelationID)
	assert.Equal(t, audit.ActorTypeOperator, evt.Actor.Type)
	assert.Equal(t, "Alice Operator", evt.Actor.ID)
	assert.Equal(t, "Alice Operator", evt.Actor.Name)
	assert.Equal(t, audit.TargetTypeClient, evt.Target.Type)
	assert.Equal(t, clientID, evt.Target.ID)
	assert.Equal(t, displayName, evt.Metadata[domain.MetaKeyDisplayName])
	assert.Equal(t, audit.ResultStatusSuccess, evt.Result.Status)
	assert.Equal(t, "dashboard-api", evt.Source.Service)
}

func TestCreateClient_FailureStillAuditsError(t *testing.T) {
	admin := &mockClientAdminPort{
		createClientFn: func(_ context.Context, _ string, _ map[string]string) (domain.ClientCreated, error) {
			return domain.ClientCreated{}, upstream.ErrUpstreamUnavailable
		},
	}
	auditRec := &recordingAuditEmitter{}
	ctx := operator.WithIdentity(context.Background(), operator.Identity{Name: "Alice Operator"})

	svc := NewUsersService(admin, &mockSessionManagerPort{}, auditRec, UsersServiceConfig{})
	_, err := svc.CreateClient(ctx, "acme", nil)
	require.Error(t, err)
	require.Len(t, auditRec.events, 1)
	assert.Equal(t, domain.ActionClientCreate, auditRec.events[0].Action)
	assert.Equal(t, audit.ResultStatusError, auditRec.events[0].Result.Status)
	assert.Empty(t, auditRec.events[0].Target.ID)
}

func TestDeleteClient_EmitsPairedAuditOnSuccess(t *testing.T) {
	exporter := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	otel.SetTracerProvider(tp)
	t.Cleanup(func() { otel.SetTracerProvider(traceNoop.NewTracerProvider()) })

	clientID := testDetailClientID
	admin := &mockClientAdminPort{
		deleteClientFn: func(_ context.Context, id string) error {
			assert.Equal(t, clientID, id)
			return nil
		},
	}
	auditRec := &recordingAuditEmitter{}

	ctx := operator.WithIdentity(context.Background(), operator.Identity{Name: "Bob Operator"})
	ctx, span := tp.Tracer("test").Start(ctx, "delete")
	defer span.End()
	traceID := span.SpanContext().TraceID().String()

	svc := NewUsersService(admin, &mockSessionManagerPort{}, auditRec, UsersServiceConfig{})
	require.NoError(t, svc.DeleteClient(ctx, clientID))
	require.Len(t, auditRec.events, 1)
	evt := auditRec.events[0]
	assert.Equal(t, domain.ActionClientDelete, evt.Action)
	assert.Equal(t, traceID, evt.CorrelationID)
	assert.Equal(t, audit.ActorTypeOperator, evt.Actor.Type)
	assert.Equal(t, "Bob Operator", evt.Actor.ID)
	assert.Equal(t, clientID, evt.Target.ID)
	assert.Equal(t, audit.ResultStatusSuccess, evt.Result.Status)
}

func TestDeleteClient_DeniedStillAudits(t *testing.T) {
	admin := &mockClientAdminPort{
		deleteClientFn: func(_ context.Context, _ string) error {
			return upstream.ErrUpstreamDenied
		},
	}
	auditRec := &recordingAuditEmitter{}

	svc := NewUsersService(admin, &mockSessionManagerPort{}, auditRec, UsersServiceConfig{})
	err := svc.DeleteClient(context.Background(), testDetailClientID)
	require.Error(t, err)
	require.Len(t, auditRec.events, 1)
	assert.Equal(t, audit.ResultStatusDenied, auditRec.events[0].Result.Status)
}

func TestDeleteClient_NotFoundStillAuditsError(t *testing.T) {
	admin := &mockClientAdminPort{
		deleteClientFn: func(_ context.Context, _ string) error {
			return upstream.ErrUpstreamNotFound
		},
	}
	auditRec := &recordingAuditEmitter{}

	svc := NewUsersService(admin, &mockSessionManagerPort{}, auditRec, UsersServiceConfig{})
	err := svc.DeleteClient(context.Background(), testDetailClientID)
	require.Error(t, err)
	require.Len(t, auditRec.events, 1)
	assert.Equal(t, audit.ResultStatusError, auditRec.events[0].Result.Status)
}

func TestAssignRole_EmitsPairedAuditOnSuccess(t *testing.T) {
	exporter := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	otel.SetTracerProvider(tp)
	t.Cleanup(func() { otel.SetTracerProvider(traceNoop.NewTracerProvider()) })

	const (
		clientID = testDetailClientID
		roleID   = "22222222-2222-2222-2222-222222222222"
	)
	admin := &mockClientAdminPort{
		assignRoleFn: func(_ context.Context, id, rid, assignedBy string) (domain.RoleAssignment, error) {
			assert.Equal(t, clientID, id)
			assert.Equal(t, roleID, rid)
			assert.Equal(t, "Alice Operator", assignedBy)
			return domain.RoleAssignment{ClientID: id, RoleID: rid}, nil
		},
	}
	auditRec := &recordingAuditEmitter{}

	ctx := operator.WithIdentity(context.Background(), operator.Identity{
		Name:  "Alice Operator",
		Email: "alice@example.com",
	})
	ctx, span := tp.Tracer("test").Start(ctx, "assign-role")
	defer span.End()
	traceID := span.SpanContext().TraceID().String()

	svc := NewUsersService(admin, &mockSessionManagerPort{}, auditRec, UsersServiceConfig{})
	assignment, err := svc.AssignRole(ctx, clientID, roleID)
	require.NoError(t, err)
	assert.Equal(t, roleID, assignment.RoleID)
	require.Len(t, auditRec.events, 1)
	evt := auditRec.events[0]
	assert.Equal(t, domain.ActionRoleAssign, evt.Action)
	assert.Equal(t, traceID, evt.CorrelationID)
	assert.Equal(t, audit.TargetTypeClient, evt.Target.Type)
	assert.Equal(t, clientID, evt.Target.ID)
	assert.Equal(t, roleID, evt.Metadata[domain.MetaKeyRoleID])
	assert.Equal(t, audit.ResultStatusSuccess, evt.Result.Status)
}

func TestRevokeRole_EmitsPairedAuditOnSuccess(t *testing.T) {
	const (
		clientID = testDetailClientID
		roleID   = "22222222-2222-2222-2222-222222222222"
	)
	admin := &mockClientAdminPort{
		revokeRoleFn: func(_ context.Context, id, rid string) error {
			assert.Equal(t, clientID, id)
			assert.Equal(t, roleID, rid)
			return nil
		},
	}
	auditRec := &recordingAuditEmitter{}

	svc := NewUsersService(admin, &mockSessionManagerPort{}, auditRec, UsersServiceConfig{})
	require.NoError(t, svc.RevokeRole(context.Background(), clientID, roleID))
	require.Len(t, auditRec.events, 1)
	evt := auditRec.events[0]
	assert.Equal(t, domain.ActionRoleRevoke, evt.Action)
	assert.Equal(t, clientID, evt.Target.ID)
	assert.Equal(t, roleID, evt.Metadata[domain.MetaKeyRoleID])
	assert.Equal(t, audit.ResultStatusSuccess, evt.Result.Status)
}

func TestGrantPathRule_EmitsPairedAuditOnSuccess(t *testing.T) {
	const (
		clientID = testDetailClientID
		pattern  = "secret/bff/*"
		ruleID   = "33333333-3333-3333-3333-333333333333"
	)
	admin := &mockClientAdminPort{
		grantPathRuleFn: func(_ context.Context, id, pat, createdBy string) (domain.PathRuleCreated, error) {
			assert.Equal(t, clientID, id)
			assert.Equal(t, pattern, pat)
			assert.Equal(t, "Bob Operator", createdBy)
			return domain.PathRuleCreated{
				ID: ruleID, ClientID: id, Pattern: pat,
				PatternType: "glob", Effect: "allow", CreatedAt: "2026-06-22T10:00:00Z",
			}, nil
		},
	}
	auditRec := &recordingAuditEmitter{}
	ctx := operator.WithIdentity(context.Background(), operator.Identity{Name: "Bob Operator"})

	svc := NewUsersService(admin, &mockSessionManagerPort{}, auditRec, UsersServiceConfig{})
	created, err := svc.GrantPathRule(ctx, clientID, pattern)
	require.NoError(t, err)
	assert.Equal(t, ruleID, created.ID)
	require.Len(t, auditRec.events, 1)
	evt := auditRec.events[0]
	assert.Equal(t, domain.ActionPathRuleGrant, evt.Action)
	assert.Equal(t, clientID, evt.Target.ID)
	assert.Equal(t, pattern, evt.Metadata[domain.MetaKeyPattern])
	assert.Equal(t, ruleID, evt.Metadata[domain.MetaKeyPathRuleID])
	assert.Equal(t, audit.ResultStatusSuccess, evt.Result.Status)
}

func TestRevokePathRule_EmitsPairedAuditOnSuccess(t *testing.T) {
	const (
		clientID = testDetailClientID
		ruleID   = "33333333-3333-3333-3333-333333333333"
	)
	admin := &mockClientAdminPort{
		revokePathRuleFn: func(_ context.Context, id, rid string) error {
			assert.Equal(t, clientID, id)
			assert.Equal(t, ruleID, rid)
			return nil
		},
	}
	auditRec := &recordingAuditEmitter{}

	svc := NewUsersService(admin, &mockSessionManagerPort{}, auditRec, UsersServiceConfig{})
	require.NoError(t, svc.RevokePathRule(context.Background(), clientID, ruleID))
	require.Len(t, auditRec.events, 1)
	evt := auditRec.events[0]
	assert.Equal(t, domain.ActionPathRuleRevoke, evt.Action)
	assert.Equal(t, clientID, evt.Target.ID)
	assert.Equal(t, ruleID, evt.Metadata[domain.MetaKeyPathRuleID])
	assert.Equal(t, audit.ResultStatusSuccess, evt.Result.Status)
}

func TestAssignRole_FailureStillAuditsError(t *testing.T) {
	admin := &mockClientAdminPort{
		assignRoleFn: func(_ context.Context, _, _, _ string) (domain.RoleAssignment, error) {
			return domain.RoleAssignment{}, upstream.ErrUpstreamNotFound
		},
	}
	auditRec := &recordingAuditEmitter{}

	svc := NewUsersService(admin, &mockSessionManagerPort{}, auditRec, UsersServiceConfig{})
	_, err := svc.AssignRole(context.Background(), testDetailClientID, "22222222-2222-2222-2222-222222222222")
	require.Error(t, err)
	require.Len(t, auditRec.events, 1)
	assert.Equal(t, domain.ActionRoleAssign, auditRec.events[0].Action)
	assert.Equal(t, audit.ResultStatusError, auditRec.events[0].Result.Status)
}
