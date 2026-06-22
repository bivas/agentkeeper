package postgres

import "github.com/bivas/agentkeeper/internal/session/domain"

// BuildListQueryForTest exposes buildListQuery for system-test assertions.
func BuildListQueryForTest(filter domain.SessionFilter) (string, []any) {
	return buildListQuery(filter)
}
