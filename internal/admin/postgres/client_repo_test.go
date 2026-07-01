//go:build system

package postgres_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/internal/admin/domain"
	adminpg "github.com/bivas/agentkeeper/internal/admin/postgres"
)

func newClientRepo(t *testing.T, pool *pgxpool.Pool) *adminpg.ClientRepository {
	t.Helper()
	repo, err := adminpg.NewClientRepository(pool, noopMeter(), noopTracer())
	require.NoError(t, err)
	return repo
}

func TestClientRepository_Create(t *testing.T) {
	pool := setupTestDB(t)
	repo := newClientRepo(t, pool)
	ctx := context.Background()

	client := &domain.Client{
		ID:          uuid.New(),
		DisplayName: "test-client",
		Status:      domain.ClientStatusActive,
		Metadata:    map[string]string{"env": "test"},
	}

	err := repo.Create(ctx, client)
	require.NoError(t, err)

	got, err := repo.GetByID(ctx, client.ID)
	require.NoError(t, err)
	assert.Equal(t, client.ID, got.ID)
	assert.Equal(t, "test-client", got.DisplayName)
	assert.Equal(t, domain.ClientStatusActive, got.Status)
	assert.Equal(t, "test", got.Metadata["env"])
	assert.False(t, got.CreatedAt.IsZero())
	assert.False(t, got.UpdatedAt.IsZero())
	assert.Nil(t, got.DeletedAt)
}

func TestClientRepository_GetByID_NotFound(t *testing.T) {
	pool := setupTestDB(t)
	repo := newClientRepo(t, pool)
	ctx := context.Background()

	_, err := repo.GetByID(ctx, uuid.New())
	assert.ErrorIs(t, err, domain.ErrNotFound)
}

func TestClientRepository_GetProfile(t *testing.T) {
	pool := setupTestDB(t)
	clientRepo := newClientRepo(t, pool)
	roleRepo := newRoleRepo(t, pool)
	crRepo := newClientRoleRepo(t, pool)
	prRepo := newPathRuleRepo(t, pool)
	ctx := context.Background()

	client := &domain.Client{
		ID:          uuid.New(),
		DisplayName: "profile-client",
		Status:      domain.ClientStatusActive,
	}
	require.NoError(t, clientRepo.Create(ctx, client))

	roles, err := roleRepo.List(ctx)
	require.NoError(t, err)
	require.NotEmpty(t, roles)
	readerRole := roles[0]

	require.NoError(t, crRepo.Assign(ctx, &domain.ClientRoleAssignment{
		ClientID:   client.ID,
		RoleID:     readerRole.ID,
		AssignedBy: "test",
	}))

	rule := &domain.PathRule{
		ID:          uuid.New(),
		ClientID:    client.ID,
		Pattern:     "secrets/db-pass",
		PatternType: domain.PatternTypeExact,
		Effect:      "allow",
		CreatedBy:   "test",
	}
	require.NoError(t, prRepo.Grant(ctx, rule))

	profile, err := clientRepo.GetProfile(ctx, client.ID)
	require.NoError(t, err)
	assert.Equal(t, client.ID, profile.Client.ID)
	assert.Len(t, profile.Roles, 1)
	assert.Equal(t, readerRole.Name, profile.Roles[0].Name)
	assert.Len(t, profile.PathRules, 1)
	assert.Equal(t, "secrets/db-pass", profile.PathRules[0].Pattern)
}

func TestClientRepository_Delete(t *testing.T) {
	pool := setupTestDB(t)
	repo := newClientRepo(t, pool)
	ctx := context.Background()

	client := &domain.Client{
		ID:          uuid.New(),
		DisplayName: "delete-me",
		Status:      domain.ClientStatusActive,
	}
	require.NoError(t, repo.Create(ctx, client))

	err := repo.Delete(ctx, client.ID)
	require.NoError(t, err)

	got, err := repo.GetByID(ctx, client.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.ClientStatusDeleted, got.Status)
	assert.NotNil(t, got.DeletedAt)
}

func TestClientRepository_Delete_NotFound(t *testing.T) {
	pool := setupTestDB(t)
	repo := newClientRepo(t, pool)
	ctx := context.Background()

	err := repo.Delete(ctx, uuid.New())
	assert.ErrorIs(t, err, domain.ErrNotFound)
}

func TestClientRepository_IsDisplayNameUnique(t *testing.T) {
	pool := setupTestDB(t)
	repo := newClientRepo(t, pool)
	ctx := context.Background()

	unique, err := repo.IsDisplayNameUnique(ctx, "unique-name")
	require.NoError(t, err)
	assert.True(t, unique)

	client := &domain.Client{
		ID:          uuid.New(),
		DisplayName: "unique-name",
		Status:      domain.ClientStatusActive,
	}
	require.NoError(t, repo.Create(ctx, client))

	unique, err = repo.IsDisplayNameUnique(ctx, "unique-name")
	require.NoError(t, err)
	assert.False(t, unique)
}

// T097 / T199: Delete with atomic active-client guard.
func TestClientRepository_Delete_AlreadyDeleted_ReturnsNotFound(t *testing.T) {
	pool := setupTestDB(t)
	repo := newClientRepo(t, pool)
	ctx := context.Background()

	client := &domain.Client{
		ID:          uuid.New(),
		DisplayName: "exists-error-test",
		Status:      domain.ClientStatusActive,
	}
	require.NoError(t, repo.Create(ctx, client))
	require.NoError(t, repo.Delete(ctx, client.ID))

	err := repo.Delete(ctx, client.ID)
	assert.ErrorIs(t, err, domain.ErrNotFound, "second delete should return ErrNotFound")
}

func TestClientRepository_Delete_PropagatesDBError(t *testing.T) {
	pool := setupTestDB(t)
	repo := newClientRepo(t, pool)

	cancelledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	err := repo.Delete(cancelledCtx, uuid.New())
	require.Error(t, err, "should propagate DB error")
	assert.NotErrorIs(t, err, domain.ErrNotFound, "infra error must not be masked as ErrNotFound")
}

func TestClientRepository_UniqueNameConstraint_AllowsDeletedDuplicate(t *testing.T) {
	pool := setupTestDB(t)
	repo := newClientRepo(t, pool)
	ctx := context.Background()

	c1 := &domain.Client{
		ID:          uuid.New(),
		DisplayName: "reusable-name",
		Status:      domain.ClientStatusActive,
	}
	require.NoError(t, repo.Create(ctx, c1))
	require.NoError(t, repo.Delete(ctx, c1.ID))

	c2 := &domain.Client{
		ID:          uuid.New(),
		DisplayName: "reusable-name",
		Status:      domain.ClientStatusActive,
	}
	err := repo.Create(ctx, c2)
	assert.NoError(t, err, "should allow creating a client with same name as a deleted client")
}

func seedClientsForList(t *testing.T, repo *adminpg.ClientRepository, count int) []domain.Client {
	t.Helper()
	ctx := context.Background()
	clients := make([]domain.Client, 0, count)
	for i := 0; i < count; i++ {
		client := &domain.Client{
			ID:          uuid.New(),
			DisplayName: fmt.Sprintf("list-client-%03d", i),
			Status:      domain.ClientStatusActive,
		}
		require.NoError(t, repo.Create(ctx, client))
		clients = append(clients, *client)
	}
	return clients
}

func TestClientRepository_List_KeysetPagingNoGapsOrDuplicates(t *testing.T) {
	pool := setupTestDB(t)
	repo := newClientRepo(t, pool)
	ctx := context.Background()

	seedClientsForList(t, repo, 12)
	pageSize := 5

	seen := make(map[uuid.UUID]bool)
	var cursor *domain.ClientCursor

	for pageNum := 0; pageNum < 10; pageNum++ {
		q := domain.ListClientsQuery{PageSize: pageSize, Cursor: cursor}
		page, err := repo.List(ctx, q)
		require.NoError(t, err)

		for _, profile := range page.Clients {
			assert.False(t, seen[profile.Client.ID], "duplicate client %s on page %d", profile.Client.ID, pageNum)
			seen[profile.Client.ID] = true
		}

		if page.NextCursor == nil {
			break
		}
		cursor = page.NextCursor
	}

	assert.Len(t, seen, 12, "every seeded client should appear exactly once")
}

func TestClientRepository_List_PageSizePlusOneNextCursor(t *testing.T) {
	pool := setupTestDB(t)
	repo := newClientRepo(t, pool)
	ctx := context.Background()

	seedClientsForList(t, repo, 6)
	pageSize := 5

	page, err := repo.List(ctx, domain.ListClientsQuery{PageSize: pageSize})
	require.NoError(t, err)
	assert.Len(t, page.Clients, pageSize)
	require.NotNil(t, page.NextCursor)

	lastOnPage := page.Clients[pageSize-1]
	assert.Equal(t, lastOnPage.Client.CreatedAt, page.NextCursor.CreatedAt)
	assert.Equal(t, lastOnPage.Client.ID, page.NextCursor.ID)
}

func TestClientRepository_List_OffsetPaging(t *testing.T) {
	pool := setupTestDB(t)
	repo := newClientRepo(t, pool)
	ctx := context.Background()

	seedClientsForList(t, repo, 8)
	pageSize := 3
	offset := 3

	page, err := repo.List(ctx, domain.ListClientsQuery{PageSize: pageSize, Offset: &offset})
	require.NoError(t, err)
	require.Len(t, page.Clients, pageSize)

	firstPage, err := repo.List(ctx, domain.ListClientsQuery{PageSize: pageSize + offset})
	require.NoError(t, err)
	require.Len(t, firstPage.Clients, pageSize+offset)

	for i := 0; i < pageSize; i++ {
		assert.Equal(t, firstPage.Clients[offset+i].Client.ID, page.Clients[i].Client.ID)
	}
}

func TestClientRepository_List_OrderingByCreatedAtAndID(t *testing.T) {
	pool := setupTestDB(t)
	repo := newClientRepo(t, pool)
	ctx := context.Background()

	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	clients := []domain.Client{
		{ID: uuid.MustParse("00000000-0000-0000-0000-000000000003"), DisplayName: "c3", Status: domain.ClientStatusActive, CreatedAt: base, UpdatedAt: base},
		{ID: uuid.MustParse("00000000-0000-0000-0000-000000000001"), DisplayName: "c1", Status: domain.ClientStatusActive, CreatedAt: base, UpdatedAt: base},
		{ID: uuid.MustParse("00000000-0000-0000-0000-000000000002"), DisplayName: "c2", Status: domain.ClientStatusActive, CreatedAt: base.Add(time.Hour), UpdatedAt: base.Add(time.Hour)},
	}

	for i := range clients {
		metaJSON, err := json.Marshal(clients[i].Metadata)
		require.NoError(t, err)
		_, err = pool.Exec(ctx,
			`INSERT INTO clients (id, display_name, status, metadata, created_at, updated_at)
			 VALUES ($1, $2, $3, $4, $5, $6)`,
			clients[i].ID, clients[i].DisplayName, string(clients[i].Status), metaJSON, clients[i].CreatedAt, clients[i].UpdatedAt,
		)
		require.NoError(t, err)
	}

	page, err := repo.List(ctx, domain.ListClientsQuery{PageSize: 10})
	require.NoError(t, err)
	require.Len(t, page.Clients, 3)

	c1 := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	c3 := uuid.MustParse("00000000-0000-0000-0000-000000000003")
	c2 := uuid.MustParse("00000000-0000-0000-0000-000000000002")
	assert.Equal(t, c1, page.Clients[0].Client.ID)
	assert.Equal(t, c3, page.Clients[1].Client.ID)
	assert.Equal(t, c2, page.Clients[2].Client.ID)
}

func TestClientRepository_List_BatchedRolesAndPathRules(t *testing.T) {
	pool := setupTestDB(t)
	repo := newClientRepo(t, pool)
	roleRepo := newRoleRepo(t, pool)
	crRepo := newClientRoleRepo(t, pool)
	prRepo := newPathRuleRepo(t, pool)
	ctx := context.Background()

	client := &domain.Client{
		ID:          uuid.New(),
		DisplayName: "profile-list-client",
		Status:      domain.ClientStatusActive,
	}
	require.NoError(t, repo.Create(ctx, client))

	roles, err := roleRepo.List(ctx)
	require.NoError(t, err)
	require.NotEmpty(t, roles)
	require.NoError(t, crRepo.Assign(ctx, &domain.ClientRoleAssignment{
		ClientID: client.ID, RoleID: roles[0].ID, AssignedBy: "test",
	}))
	require.NoError(t, prRepo.Grant(ctx, &domain.PathRule{
		ID: uuid.New(), ClientID: client.ID, Pattern: "secrets/db-pass",
		PatternType: domain.PatternTypeExact, Effect: "allow", CreatedBy: "test",
	}))

	page, err := repo.List(ctx, domain.ListClientsQuery{PageSize: 10})
	require.NoError(t, err)

	var found *domain.ClientProfile
	for i := range page.Clients {
		if page.Clients[i].Client.ID == client.ID {
			found = &page.Clients[i]
			break
		}
	}
	require.NotNil(t, found)
	assert.Len(t, found.Roles, 1)
	assert.Equal(t, roles[0].Name, found.Roles[0].Name)
	assert.Len(t, found.PathRules, 1)
	assert.Equal(t, "secrets/db-pass", found.PathRules[0].Pattern)
}

func TestClientRepository_List_StaleCursorReturnsEmptyPage(t *testing.T) {
	pool := setupTestDB(t)
	repo := newClientRepo(t, pool)
	ctx := context.Background()

	seedClientsForList(t, repo, 3)
	stale := domain.ClientCursor{
		CreatedAt: time.Now().UTC().Add(24 * time.Hour),
		ID:        uuid.New(),
	}

	page, err := repo.List(ctx, domain.ListClientsQuery{PageSize: 5, Cursor: &stale})
	require.NoError(t, err)
	assert.Empty(t, page.Clients)
	assert.Nil(t, page.NextCursor)
}

func TestClientRepository_List_KeysetBoundedWork(t *testing.T) {
	pool := setupTestDB(t)
	repo := newClientRepo(t, pool)
	ctx := context.Background()

	seedClientsForList(t, repo, 40)
	pageSize := 5
	limit := pageSize + 1

	maxRows := maxActualRowsFromExplain(t, pool, ctx,
		`EXPLAIN (ANALYZE, BUFFERS) SELECT id FROM clients ORDER BY created_at ASC, id ASC LIMIT $1`,
		limit,
	)
	assert.LessOrEqual(t, maxRows, limit, "first-page keyset query should scan at most pageSize+1 rows")

	page, err := repo.List(ctx, domain.ListClientsQuery{PageSize: pageSize})
	require.NoError(t, err)
	require.NotNil(t, page.NextCursor)

	maxRows = maxActualRowsFromExplain(t, pool, ctx,
		`EXPLAIN (ANALYZE, BUFFERS) SELECT id FROM clients WHERE (created_at, id) > ($1, $2) ORDER BY created_at ASC, id ASC LIMIT $3`,
		page.NextCursor.CreatedAt, page.NextCursor.ID, limit,
	)
	assert.LessOrEqual(t, maxRows, limit, "subsequent keyset query should scan at most pageSize+1 rows")
}

func setClientStatus(t *testing.T, pool *pgxpool.Pool, id uuid.UUID, status domain.ClientStatus) {
	t.Helper()
	_, err := pool.Exec(context.Background(), `UPDATE clients SET status = $1 WHERE id = $2`, string(status), id)
	require.NoError(t, err)
}

func seedClientsWithStatuses(t *testing.T, repo *adminpg.ClientRepository, pool *pgxpool.Pool, statuses []domain.ClientStatus) []domain.Client {
	t.Helper()
	ctx := context.Background()
	clients := make([]domain.Client, 0, len(statuses))
	for i, status := range statuses {
		client := &domain.Client{
			ID:          uuid.New(),
			DisplayName: fmt.Sprintf("status-client-%d-%s", i, status),
			Status:      domain.ClientStatusActive,
		}
		require.NoError(t, repo.Create(ctx, client))
		if status != domain.ClientStatusActive {
			setClientStatus(t, pool, client.ID, status)
			client.Status = status
		}
		clients = append(clients, *client)
	}
	return clients
}

func TestClientRepository_List_StatusFilterSingle(t *testing.T) {
	pool := setupTestDB(t)
	repo := newClientRepo(t, pool)
	ctx := context.Background()

	seedClientsWithStatuses(t, repo, pool, []domain.ClientStatus{
		domain.ClientStatusActive,
		domain.ClientStatusSuspended,
		domain.ClientStatusDeleted,
	})

	page, err := repo.List(ctx, domain.ListClientsQuery{
		PageSize: 10,
		Statuses: []domain.ClientStatus{domain.ClientStatusActive},
	})
	require.NoError(t, err)
	require.NotEmpty(t, page.Clients)
	for _, profile := range page.Clients {
		assert.Equal(t, domain.ClientStatusActive, profile.Client.Status)
	}
}

func TestClientRepository_List_StatusFilterMultiple(t *testing.T) {
	pool := setupTestDB(t)
	repo := newClientRepo(t, pool)
	ctx := context.Background()

	seeded := seedClientsWithStatuses(t, repo, pool, []domain.ClientStatus{
		domain.ClientStatusActive,
		domain.ClientStatusSuspended,
		domain.ClientStatusDeleted,
	})

	page, err := repo.List(ctx, domain.ListClientsQuery{
		PageSize: 10,
		Statuses: []domain.ClientStatus{domain.ClientStatusActive, domain.ClientStatusSuspended},
	})
	require.NoError(t, err)
	require.Len(t, page.Clients, 2)

	got := make(map[uuid.UUID]bool)
	for _, profile := range page.Clients {
		got[profile.Client.ID] = true
		assert.Contains(t, []domain.ClientStatus{domain.ClientStatusActive, domain.ClientStatusSuspended}, profile.Client.Status)
	}
	for _, c := range seeded {
		if c.Status == domain.ClientStatusActive || c.Status == domain.ClientStatusSuspended {
			assert.True(t, got[c.ID], "expected client %s with status %s", c.ID, c.Status)
		}
	}
}

func TestClientRepository_List_NoStatusFilterIncludesDeleted(t *testing.T) {
	pool := setupTestDB(t)
	repo := newClientRepo(t, pool)
	ctx := context.Background()

	seeded := seedClientsWithStatuses(t, repo, pool, []domain.ClientStatus{
		domain.ClientStatusActive,
		domain.ClientStatusSuspended,
		domain.ClientStatusDeleted,
	})

	page, err := repo.List(ctx, domain.ListClientsQuery{PageSize: 10})
	require.NoError(t, err)
	require.Len(t, page.Clients, len(seeded))

	got := make(map[uuid.UUID]domain.ClientStatus)
	for _, profile := range page.Clients {
		got[profile.Client.ID] = profile.Client.Status
	}
	for _, c := range seeded {
		assert.Equal(t, c.Status, got[c.ID])
	}
}

func TestClientRepository_List_StatusFilterWithPaging(t *testing.T) {
	pool := setupTestDB(t)
	repo := newClientRepo(t, pool)
	ctx := context.Background()

	var statuses []domain.ClientStatus
	for i := 0; i < 8; i++ {
		statuses = append(statuses, domain.ClientStatusActive)
	}
	for i := 0; i < 4; i++ {
		statuses = append(statuses, domain.ClientStatusSuspended)
	}
	seedClientsWithStatuses(t, repo, pool, statuses)

	pageSize := 3
	seen := make(map[uuid.UUID]bool)
	var cursor *domain.ClientCursor

	for pageNum := 0; pageNum < 10; pageNum++ {
		page, err := repo.List(ctx, domain.ListClientsQuery{
			PageSize: pageSize,
			Cursor:   cursor,
			Statuses: []domain.ClientStatus{domain.ClientStatusActive},
		})
		require.NoError(t, err)

		for _, profile := range page.Clients {
			assert.Equal(t, domain.ClientStatusActive, profile.Client.Status)
			assert.False(t, seen[profile.Client.ID], "duplicate on page %d", pageNum)
			seen[profile.Client.ID] = true
		}

		if page.NextCursor == nil {
			break
		}
		cursor = page.NextCursor
	}

	assert.Len(t, seen, 8, "all active clients should appear exactly once across pages")
}

func seedClientsWithDisplayNames(t *testing.T, repo *adminpg.ClientRepository, pool *pgxpool.Pool, specs []struct {
	name   string
	status domain.ClientStatus
}) []domain.Client {
	t.Helper()
	ctx := context.Background()
	clients := make([]domain.Client, 0, len(specs))
	for _, spec := range specs {
		client := &domain.Client{
			ID:          uuid.New(),
			DisplayName: spec.name,
			Status:      domain.ClientStatusActive,
		}
		require.NoError(t, repo.Create(ctx, client))
		if spec.status != domain.ClientStatusActive {
			setClientStatus(t, pool, client.ID, spec.status)
			client.Status = spec.status
		}
		clients = append(clients, *client)
	}
	return clients
}

func displayNamesFromPage(page *domain.ClientPage) []string {
	names := make([]string, len(page.Clients))
	for i, profile := range page.Clients {
		names[i] = profile.Client.DisplayName
	}
	return names
}

func TestClientRepository_List_NameSearchCaseInsensitive(t *testing.T) {
	pool := setupTestDB(t)
	repo := newClientRepo(t, pool)
	ctx := context.Background()

	seedClientsWithDisplayNames(t, repo, pool, []struct {
		name   string
		status domain.ClientStatus
	}{
		{name: "Alpha Bot", status: domain.ClientStatusActive},
		{name: "beta-agent", status: domain.ClientStatusActive},
		{name: "Gamma Service", status: domain.ClientStatusActive},
	})

	page, err := repo.List(ctx, domain.ListClientsQuery{PageSize: 10, NameQuery: "BOT"})
	require.NoError(t, err)
	require.Len(t, page.Clients, 1)
	assert.Equal(t, "Alpha Bot", page.Clients[0].Client.DisplayName)
}

func TestClientRepository_List_NameSearchMetacharactersLiteral(t *testing.T) {
	pool := setupTestDB(t)
	repo := newClientRepo(t, pool)
	ctx := context.Background()

	seedClientsWithDisplayNames(t, repo, pool, []struct {
		name   string
		status domain.ClientStatus
	}{
		{name: "100% complete", status: domain.ClientStatusActive},
		{name: "agent_v1", status: domain.ClientStatusActive},
		{name: `path\backslash`, status: domain.ClientStatusActive},
		{name: "plain-agent", status: domain.ClientStatusActive},
	})

	for _, tc := range []struct {
		query    string
		wantName string
	}{
		{query: "100%", wantName: "100% complete"},
		{query: "_v1", wantName: "agent_v1"},
		{query: `\back`, wantName: `path\backslash`},
	} {
		t.Run(tc.query, func(t *testing.T) {
			page, err := repo.List(ctx, domain.ListClientsQuery{PageSize: 10, NameQuery: tc.query})
			require.NoError(t, err)
			names := displayNamesFromPage(page)
			assert.Contains(t, names, tc.wantName)
			for _, name := range names {
				assert.Contains(t, strings.ToLower(name), strings.ToLower(tc.query))
			}
		})
	}

	page, err := repo.List(ctx, domain.ListClientsQuery{PageSize: 10, NameQuery: "%"})
	require.NoError(t, err)
	assert.Len(t, page.Clients, 1)
	assert.Equal(t, "100% complete", page.Clients[0].Client.DisplayName)
}

func TestClientRepository_List_NameSearchWithStatusFilter(t *testing.T) {
	pool := setupTestDB(t)
	repo := newClientRepo(t, pool)
	ctx := context.Background()

	seeded := seedClientsWithDisplayNames(t, repo, pool, []struct {
		name   string
		status domain.ClientStatus
	}{
		{name: "search-bot-active", status: domain.ClientStatusActive},
		{name: "search-bot-suspended", status: domain.ClientStatusSuspended},
		{name: "other-agent", status: domain.ClientStatusActive},
	})

	page, err := repo.List(ctx, domain.ListClientsQuery{
		PageSize:  10,
		NameQuery: "search-bot",
		Statuses:  []domain.ClientStatus{domain.ClientStatusActive},
	})
	require.NoError(t, err)
	require.Len(t, page.Clients, 1)
	assert.Equal(t, "search-bot-active", page.Clients[0].Client.DisplayName)
	assert.Equal(t, domain.ClientStatusActive, page.Clients[0].Client.Status)

	for _, c := range seeded {
		if c.DisplayName == "search-bot-suspended" {
			assert.NotEqual(t, c.ID, page.Clients[0].Client.ID)
		}
	}
}

func seedClientsForSort(t *testing.T, repo *adminpg.ClientRepository, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	base := time.Date(2026, 2, 1, 12, 0, 0, 0, time.UTC)
	clients := []domain.Client{
		{
			ID:          uuid.MustParse("00000000-0000-0000-0000-000000000001"),
			DisplayName: "Zulu",
			Status:      domain.ClientStatusSuspended,
			CreatedAt:   base,
			UpdatedAt:   base.Add(3 * time.Hour),
		},
		{
			ID:          uuid.MustParse("00000000-0000-0000-0000-000000000002"),
			DisplayName: "Alpha",
			Status:      domain.ClientStatusActive,
			CreatedAt:   base.Add(time.Hour),
			UpdatedAt:   base.Add(time.Hour),
		},
		{
			ID:          uuid.MustParse("00000000-0000-0000-0000-000000000003"),
			DisplayName: "Mike",
			Status:      domain.ClientStatusActive,
			CreatedAt:   base.Add(2 * time.Hour),
			UpdatedAt:   base.Add(2 * time.Hour),
		},
	}

	for i := range clients {
		metaJSON, err := json.Marshal(clients[i].Metadata)
		require.NoError(t, err)
		_, err = pool.Exec(ctx,
			`INSERT INTO clients (id, display_name, status, metadata, created_at, updated_at)
			 VALUES ($1, $2, $3, $4, $5, $6)`,
			clients[i].ID, clients[i].DisplayName, string(clients[i].Status), metaJSON, clients[i].CreatedAt, clients[i].UpdatedAt,
		)
		require.NoError(t, err)
	}
}

func TestClientRepository_List_SortByDisplayNameAsc(t *testing.T) {
	pool := setupTestDB(t)
	repo := newClientRepo(t, pool)
	ctx := context.Background()
	seedClientsForSort(t, repo, pool)

	page, err := repo.List(ctx, domain.ListClientsQuery{
		PageSize: 10,
		SortBy:   "display_name",
		SortDir:  "asc",
	})
	require.NoError(t, err)
	require.Len(t, page.Clients, 3)
	assert.Equal(t, "Alpha", page.Clients[0].Client.DisplayName)
	assert.Equal(t, "Mike", page.Clients[1].Client.DisplayName)
	assert.Equal(t, "Zulu", page.Clients[2].Client.DisplayName)
}

func TestClientRepository_List_SortByStatusDesc(t *testing.T) {
	pool := setupTestDB(t)
	repo := newClientRepo(t, pool)
	ctx := context.Background()
	seedClientsForSort(t, repo, pool)

	page, err := repo.List(ctx, domain.ListClientsQuery{
		PageSize: 10,
		SortBy:   "status",
		SortDir:  "desc",
	})
	require.NoError(t, err)
	require.Len(t, page.Clients, 3)
	assert.Equal(t, domain.ClientStatusSuspended, page.Clients[0].Client.Status)
}

func TestClientRepository_List_SortByCreatedAtDesc(t *testing.T) {
	pool := setupTestDB(t)
	repo := newClientRepo(t, pool)
	ctx := context.Background()
	seedClientsForSort(t, repo, pool)

	page, err := repo.List(ctx, domain.ListClientsQuery{
		PageSize: 10,
		SortBy:   "created_at",
		SortDir:  "desc",
	})
	require.NoError(t, err)
	require.Len(t, page.Clients, 3)
	assert.Equal(t, uuid.MustParse("00000000-0000-0000-0000-000000000003"), page.Clients[0].Client.ID)
}

func TestClientRepository_List_SortByUpdatedAtAsc(t *testing.T) {
	pool := setupTestDB(t)
	repo := newClientRepo(t, pool)
	ctx := context.Background()
	seedClientsForSort(t, repo, pool)

	page, err := repo.List(ctx, domain.ListClientsQuery{
		PageSize: 10,
		SortBy:   "updated_at",
		SortDir:  "asc",
	})
	require.NoError(t, err)
	require.Len(t, page.Clients, 3)
	assert.Equal(t, uuid.MustParse("00000000-0000-0000-0000-000000000002"), page.Clients[0].Client.ID)
}

func TestClientRepository_List_InvalidSortByFallsBackToDefaultOrdering(t *testing.T) {
	pool := setupTestDB(t)
	repo := newClientRepo(t, pool)
	ctx := context.Background()
	seedClientsForSort(t, repo, pool)

	page, err := repo.List(ctx, domain.ListClientsQuery{
		PageSize: 10,
		SortBy:   "DROP TABLE clients",
		SortDir:  "desc",
	})
	require.NoError(t, err)
	require.Len(t, page.Clients, 3)
	assert.Equal(t, uuid.MustParse("00000000-0000-0000-0000-000000000001"), page.Clients[0].Client.ID)
}

func TestClientRepository_List_CustomSortIgnoresCursor(t *testing.T) {
	pool := setupTestDB(t)
	repo := newClientRepo(t, pool)
	ctx := context.Background()
	seedClientsForSort(t, repo, pool)

	stale := domain.ClientCursor{
		CreatedAt: time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC),
		ID:        uuid.New(),
	}

	page, err := repo.List(ctx, domain.ListClientsQuery{
		PageSize: 10,
		Cursor:    &stale,
		SortBy:    "display_name",
		SortDir:   "asc",
	})
	require.NoError(t, err)
	require.Len(t, page.Clients, 3)
	assert.Equal(t, "Alpha", page.Clients[0].Client.DisplayName)
}

func maxActualRowsFromExplain(t *testing.T, pool *pgxpool.Pool, ctx context.Context, query string, args ...any) int {
	t.Helper()
	rows, err := pool.Query(ctx, query, args...)
	require.NoError(t, err)
	defer rows.Close()

	maxRows := 0
	for rows.Next() {
		var line string
		require.NoError(t, rows.Scan(&line))
		if idx := strings.Index(line, "actual rows="); idx >= 0 {
			val := line[idx+len("actual rows="):]
			end := strings.IndexAny(val, " )")
			if end > 0 {
				val = val[:end]
			}
			n, err := strconv.Atoi(val)
			if err == nil && n > maxRows {
				maxRows = n
			}
		}
	}
	require.NoError(t, rows.Err())
	return maxRows
}
