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

type bffRoleAssignmentResp struct {
	ClientID string `json:"clientId"`
	RoleID   string `json:"roleId"`
}

type bffPathRuleCreatedResp struct {
	ID          string `json:"id"`
	ClientID    string `json:"clientId"`
	Pattern     string `json:"pattern"`
	PatternType string `json:"patternType"`
	Effect      string `json:"effect"`
	CreatedAt   string `json:"createdAt"`
}

// TestUS4_BFFUsersRolesPaths verifies assign/revoke role and grant/revoke path-rule
// flows with operator-attributed downstream records and paired audit trails.
func TestUS4_BFFUsersRolesPaths(t *testing.T) {
	const (
		operatorName  = "Eve Operator"
		operatorEmail = "eve@example.com"
	)

	env := setupBFFUsersTestEnv(t)
	client := createBFFUsersTestClient(t, env, "bff-us4-roles-paths")

	resp := env.postJSONAdmin(t, "/v1/roles", map[string]interface{}{"name": "bff-us4-role"})
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	role := decodeBody[adminRoleResp](t, resp)

	beforeAssign := env.auditEventCount(t)
	assignResp := env.postJSONWithOperator(t, fmt.Sprintf("/api/users/%s/roles", client.ID), map[string]interface{}{
		"roleId": role.ID,
	}, operatorName, operatorEmail)
	require.Equal(t, http.StatusOK, assignResp.StatusCode)
	assignment := decodeBody[bffRoleAssignmentResp](t, assignResp)
	assert.Equal(t, client.ID, assignment.ClientID)
	assert.Equal(t, role.ID, assignment.RoleID)

	time.Sleep(200 * time.Millisecond)
	afterAssign := readAuditEventsFromDir(t, env.auditDir)
	require.GreaterOrEqual(t, len(afterAssign), beforeAssign+2, "assign should emit BFF intent + client-admin event")

	intentAssign := findLatestAuditEventBySourceAction(afterAssign, "dashboard-api", "role.assign")
	require.NotNil(t, intentAssign)
	adminAssign := findLatestAuditEventBySourceAction(afterAssign, "client-admin", "client.role.assign")
	require.NotNil(t, adminAssign)

	assertOperatorActor(t, intentAssign.Actor, operatorName)
	assert.Equal(t, audit.ResultStatusSuccess, intentAssign.Result.Status)
	assert.Equal(t, client.ID, intentAssign.Target.ID)
	assert.Equal(t, role.ID, intentAssign.Metadata["role_id"])
	assert.Equal(t, operatorName, adminAssign.Metadata["assigned_by"])
	assertOperatorActor(t, adminAssign.Actor, operatorName)

	beforeRevokeRole := len(afterAssign)
	revokeRoleResp := env.deleteWithOperator(t, fmt.Sprintf("/api/users/%s/roles/%s", client.ID, role.ID), operatorName, operatorEmail)
	require.Equal(t, http.StatusNoContent, revokeRoleResp.StatusCode)
	drainResponseBody(t, revokeRoleResp)

	time.Sleep(200 * time.Millisecond)
	afterRevokeRole := readAuditEventsFromDir(t, env.auditDir)
	require.GreaterOrEqual(t, len(afterRevokeRole), beforeRevokeRole+2, "revoke role should emit paired audit")

	intentRevokeRole := findLatestAuditEventBySourceAction(afterRevokeRole, "dashboard-api", "role.revoke")
	require.NotNil(t, intentRevokeRole)
	adminRevokeRole := findLatestAuditEventBySourceAction(afterRevokeRole, "client-admin", "client.role.revoke")
	require.NotNil(t, adminRevokeRole)
	assert.Equal(t, role.ID, intentRevokeRole.Metadata["role_id"])
	assertOperatorActor(t, adminRevokeRole.Actor, operatorName)

	const pattern = "secret/bff-us4/*"
	beforeGrant := len(afterRevokeRole)
	grantResp := env.postJSONWithOperator(t, fmt.Sprintf("/api/users/%s/path-rules", client.ID), map[string]interface{}{
		"pattern": pattern,
	}, operatorName, operatorEmail)
	require.Equal(t, http.StatusCreated, grantResp.StatusCode)
	pathRule := decodeBody[bffPathRuleCreatedResp](t, grantResp)
	assert.Equal(t, pattern, pathRule.Pattern)
	assert.Equal(t, client.ID, pathRule.ClientID)

	time.Sleep(200 * time.Millisecond)
	afterGrant := readAuditEventsFromDir(t, env.auditDir)
	require.GreaterOrEqual(t, len(afterGrant), beforeGrant+2, "grant path-rule should emit paired audit")

	intentGrant := findLatestAuditEventBySourceAction(afterGrant, "dashboard-api", "path_rule.grant")
	require.NotNil(t, intentGrant)
	adminGrant := findLatestAuditEventBySourceAction(afterGrant, "client-admin", "client.path.grant")
	require.NotNil(t, adminGrant)

	assert.Equal(t, pattern, intentGrant.Metadata["pattern"])
	assert.Equal(t, pathRule.ID, intentGrant.Metadata["path_rule_id"])
	assert.Equal(t, operatorName, adminGrant.Metadata["created_by"])
	assertOperatorActor(t, adminGrant.Actor, operatorName)

	beforeRevokeRule := len(afterGrant)
	revokeRuleResp := env.deleteWithOperator(t, fmt.Sprintf("/api/users/%s/path-rules/%s", client.ID, pathRule.ID), operatorName, operatorEmail)
	require.Equal(t, http.StatusNoContent, revokeRuleResp.StatusCode)
	drainResponseBody(t, revokeRuleResp)

	time.Sleep(200 * time.Millisecond)
	afterRevokeRule := readAuditEventsFromDir(t, env.auditDir)
	require.GreaterOrEqual(t, len(afterRevokeRule), beforeRevokeRule+2, "revoke path-rule should emit paired audit")

	intentRevokeRule := findLatestAuditEventBySourceAction(afterRevokeRule, "dashboard-api", "path_rule.revoke")
	require.NotNil(t, intentRevokeRule)
	adminRevokeRule := findLatestAuditEventBySourceAction(afterRevokeRule, "client-admin", "client.path.revoke")
	require.NotNil(t, adminRevokeRule)
	assert.Equal(t, pathRule.ID, intentRevokeRule.Metadata["path_rule_id"])
	assertOperatorActor(t, adminRevokeRule.Actor, operatorName)
}
