//go:build system

package system

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/pkg/audit"
)

// TestUS_BFFUsersOnboardingE2E is the authoritative AC-01 proof (FR-153 / epic #38):
// one contiguous full-stack flow — create client → assign role → grant path-rule →
// create credential → create API key — with paired operator-intent and downstream
// service audit events at each step that emits them.
func TestUS_BFFUsersOnboardingE2E(t *testing.T) {
	const (
		operatorName  = "Onboarding Operator"
		operatorEmail = "onboarding@example.com"
		displayName   = "bff-onboarding-e2e"
		roleName      = "bff-onboarding-role"
		pathPattern   = "secret/bff-onboarding/*"
	)

	env := setupBFFUsersTestEnv(t)

	// Step 1 — create client
	beforeCreate := env.auditEventCount(t)
	createResp := env.postJSONWithOperator(t, "/api/users", map[string]interface{}{
		"displayName": displayName,
		"metadata":    map[string]string{"env": "test"},
	}, operatorName, operatorEmail)
	require.Equal(t, http.StatusCreated, createResp.StatusCode)
	created := decodeBody[bffClientCreatedResp](t, createResp)
	require.NotEmpty(t, created.ID)

	time.Sleep(200 * time.Millisecond)
	afterCreate := readAuditEventsFromDir(t, env.auditDir)
	require.GreaterOrEqual(t, len(afterCreate), beforeCreate+2, "create should emit BFF intent + client-admin event")
	assertPairedAuditStep(t, afterCreate,
		"dashboard-api", "client.create",
		"client-admin", "client.create",
		operatorName, created.ID)

	// Step 2 — assign role (role seeded via client-admin)
	roleResp := env.postJSONAdmin(t, "/v1/roles", map[string]interface{}{"name": roleName})
	require.Equal(t, http.StatusCreated, roleResp.StatusCode)
	role := decodeBody[adminRoleResp](t, roleResp)

	beforeRole := len(afterCreate)
	assignResp := env.postJSONWithOperator(t, fmt.Sprintf("/api/users/%s/roles", created.ID), map[string]interface{}{
		"roleId": role.ID,
	}, operatorName, operatorEmail)
	require.Equal(t, http.StatusOK, assignResp.StatusCode)
	assignment := decodeBody[bffRoleAssignmentResp](t, assignResp)
	assert.Equal(t, created.ID, assignment.ClientID)
	assert.Equal(t, role.ID, assignment.RoleID)

	time.Sleep(200 * time.Millisecond)
	afterRole := readAuditEventsFromDir(t, env.auditDir)
	require.GreaterOrEqual(t, len(afterRole), beforeRole+2, "assign role should emit paired audit")
	assertPairedAuditStep(t, afterRole,
		"dashboard-api", "role.assign",
		"client-admin", "client.role.assign",
		operatorName, created.ID)

	// Step 3 — grant path-rule
	beforePath := len(afterRole)
	grantResp := env.postJSONWithOperator(t, fmt.Sprintf("/api/users/%s/path-rules", created.ID), map[string]interface{}{
		"pattern": pathPattern,
	}, operatorName, operatorEmail)
	require.Equal(t, http.StatusCreated, grantResp.StatusCode)
	pathRule := decodeBody[bffPathRuleCreatedResp](t, grantResp)
	assert.Equal(t, pathPattern, pathRule.Pattern)
	assert.Equal(t, created.ID, pathRule.ClientID)

	time.Sleep(200 * time.Millisecond)
	afterPath := readAuditEventsFromDir(t, env.auditDir)
	require.GreaterOrEqual(t, len(afterPath), beforePath+2, "grant path-rule should emit paired audit")
	assertPairedAuditStep(t, afterPath,
		"dashboard-api", "path_rule.grant",
		"client-admin", "client.path.grant",
		operatorName, created.ID)

	// Step 4 — create credential (session-manager has no credential audit event;
	// operator-intent is still recorded with a correlation id)
	beforeCred := len(afterPath)
	credResp := env.postJSONWithOperator(t, "/api/users/"+created.ID+"/credentials", map[string]interface{}{}, operatorName, operatorEmail)
	require.Equal(t, http.StatusCreated, credResp.StatusCode)
	createdCred := decodeBody[bffCredentialCreatedResp](t, credResp)
	require.NotEmpty(t, createdCred.CredentialID)
	require.NotEmpty(t, createdCred.Secret)

	time.Sleep(200 * time.Millisecond)
	afterCred := readAuditEventsFromDir(t, env.auditDir)
	require.Greater(t, len(afterCred), beforeCred, "credential create should emit operator-intent audit")
	intentCred := findLatestAuditEventBySourceAction(afterCred, "dashboard-api", "credential.create")
	require.NotNil(t, intentCred, "expected dashboard-api credential.create intent")
	assertOperatorActor(t, intentCred.Actor, operatorName)
	assert.Equal(t, audit.ResultStatusSuccess, intentCred.Result.Status)
	assert.Equal(t, created.ID, intentCred.Target.ID)
	assert.Equal(t, createdCred.CredentialID, intentCred.Metadata["credential_id"])
	assert.NotEmpty(t, intentCred.CorrelationID)

	// Step 5 — create API key
	beforeKey := len(afterCred)
	keyResp := env.postJSONWithOperator(t, "/api/users/"+created.ID+"/api-keys", map[string]interface{}{}, operatorName, operatorEmail)
	require.Equal(t, http.StatusCreated, keyResp.StatusCode)
	createdKey := decodeBody[bffAPIKeyCreatedResp](t, keyResp)
	require.NotEmpty(t, createdKey.Key)
	require.NotEmpty(t, createdKey.ID)

	time.Sleep(200 * time.Millisecond)
	afterKey := readAuditEventsFromDir(t, env.auditDir)
	require.GreaterOrEqual(t, len(afterKey), beforeKey+2, "api key create should emit BFF intent + session-manager event")
	assertPairedAuditStep(t, afterKey,
		"dashboard-api", "api_key.create",
		"session-manager", "apikey.created",
		operatorName, createdKey.ID)
}

// assertPairedAuditStep finds the latest operator-intent and downstream service
// audit events for one onboarding step and asserts correlation linkage.
func assertPairedAuditStep(
	t *testing.T,
	events []audit.Event,
	intentService, intentAction, downstreamService, downstreamAction, operatorName, targetID string,
) {
	t.Helper()

	intent := findLatestAuditEventBySourceAction(events, intentService, intentAction)
	require.NotNil(t, intent, "expected %s %s operator-intent event", intentService, intentAction)
	assertOperatorActor(t, intent.Actor, operatorName)
	assert.Equal(t, audit.ResultStatusSuccess, intent.Result.Status)
	assert.NotEmpty(t, intent.CorrelationID)
	if targetID != "" {
		assert.Equal(t, targetID, intent.Target.ID)
	}

	downstream := findLatestAuditEventBySourceAction(events, downstreamService, downstreamAction)
	require.NotNil(t, downstream, "expected %s %s downstream event", downstreamService, downstreamAction)
	assertOperatorActor(t, downstream.Actor, operatorName)
	if targetID != "" && downstream.Target.ID != "" {
		// API key downstream targets the key id; admin steps target the client id.
		assert.Contains(t, []string{targetID, intent.Target.ID}, downstream.Target.ID)
	}
	assert.NotEmpty(t, downstream.CorrelationID, "%s %s must stamp the correlation ID dashboard-api propagated", downstreamService, downstreamAction)
	assert.Equal(t, intent.CorrelationID, downstream.CorrelationID,
		"operator-intent and downstream audit must share the same correlation_id for one operator action")
}
