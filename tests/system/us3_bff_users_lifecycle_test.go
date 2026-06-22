//go:build system

package system

import (
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/pkg/audit"
)

type bffClientCreatedResp struct {
	ID          string            `json:"id"`
	DisplayName string            `json:"displayName"`
	Status      string            `json:"status"`
	Metadata    map[string]string `json:"metadata,omitempty"`
	CreatedAt   string            `json:"createdAt"`
	UpdatedAt   string            `json:"updatedAt"`
}

// TestUS3_BFFUsersLifecycle verifies create/delete paired audit trails and
// failure-still-audits semantics (SC-001/002, FR-012).
func TestUS3_BFFUsersLifecycle(t *testing.T) {
	const (
		operatorName  = "Dana Operator"
		operatorEmail = "dana@example.com"
	)

	env := setupBFFUsersTestEnv(t)
	beforeCount := env.auditEventCount(t)

	createResp := env.postJSONWithOperator(t, "/api/users", map[string]interface{}{
		"displayName": "bff-lifecycle-client",
		"metadata":    map[string]string{"env": "test"},
	}, operatorName, operatorEmail)
	require.Equal(t, http.StatusCreated, createResp.StatusCode)
	created := decodeBody[bffClientCreatedResp](t, createResp)
	require.NotEmpty(t, created.ID)

	time.Sleep(200 * time.Millisecond)
	afterCreate := readAuditEventsFromDir(t, env.auditDir)
	require.GreaterOrEqual(t, len(afterCreate), beforeCount+2, "create should emit BFF intent + client-admin event")

	intentCreate := findLatestAuditEventBySourceAction(afterCreate, "dashboard-api", "client.create")
	require.NotNil(t, intentCreate, "expected dashboard-api client.create intent")
	adminCreate := findLatestAuditEventBySourceAction(afterCreate, "client-admin", "client.create")
	require.NotNil(t, adminCreate, "expected client-admin client.create event")

	assertOperatorActor(t, intentCreate.Actor, operatorName)
	assert.Equal(t, audit.ResultStatusSuccess, intentCreate.Result.Status)
	assert.Equal(t, created.ID, intentCreate.Target.ID)
	assert.Equal(t, "bff-lifecycle-client", intentCreate.Metadata["displayName"])
	assert.NotEmpty(t, intentCreate.CorrelationID)
	assert.Equal(t, created.ID, adminCreate.Target.ID)

	beforeDelete := len(afterCreate)
	deleteResp := env.deleteWithOperator(t, "/api/users/"+created.ID, operatorName, operatorEmail)
	require.Equal(t, http.StatusNoContent, deleteResp.StatusCode)
	drainResponseBody(t, deleteResp)

	time.Sleep(200 * time.Millisecond)
	afterDelete := readAuditEventsFromDir(t, env.auditDir)
	require.GreaterOrEqual(t, len(afterDelete), beforeDelete+2, "delete should emit BFF intent + client-admin event")

	intentDelete := findLatestAuditEventBySourceAction(afterDelete, "dashboard-api", "client.delete")
	require.NotNil(t, intentDelete)
	adminDelete := findLatestAuditEventBySourceAction(afterDelete, "client-admin", "client.delete")
	require.NotNil(t, adminDelete)

	assert.Equal(t, audit.ResultStatusSuccess, intentDelete.Result.Status)
	assert.Equal(t, created.ID, intentDelete.Target.ID)
	assert.NotEmpty(t, intentDelete.CorrelationID)
	assert.Equal(t, created.ID, adminDelete.Target.ID)

	t.Run("downstream failure still audits intent", func(t *testing.T) {
		missingID := uuid.New().String()
		beforeFail := env.auditEventCount(t)

		failResp := env.deleteWithOperator(t, "/api/users/"+missingID, operatorName, operatorEmail)
		require.Equal(t, http.StatusNotFound, failResp.StatusCode)
		drainResponseBody(t, failResp)

		time.Sleep(200 * time.Millisecond)
		afterFail := readAuditEventsFromDir(t, env.auditDir)
		require.Greater(t, len(afterFail), beforeFail, "failed delete must still emit operator-intent event")

		intent := findLatestAuditEventBySourceAction(afterFail, "dashboard-api", "client.delete")
		require.NotNil(t, intent)
		assert.Equal(t, missingID, intent.Target.ID)
		assert.Equal(t, audit.ResultStatusError, intent.Result.Status)
		assert.NotEmpty(t, intent.Result.Reason)
	})
}

func findLatestAuditEventBySourceAction(events []audit.Event, service, action string) *audit.Event {
	var latest *audit.Event
	for i := range events {
		if events[i].Source.Service == service && events[i].Action == action {
			latest = &events[i]
		}
	}
	return latest
}
