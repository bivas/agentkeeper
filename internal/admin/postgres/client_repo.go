// Package postgres implements PostgreSQL-backed repository interfaces for the
// client-admin service.
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"

	"github.com/bivas/agentkeeper/internal/admin/domain"
)

// ClientRepository implements domain.ClientRepository with PostgreSQL.
type ClientRepository struct {
	pool *pgxpool.Pool
	inst *dbInstrument
}

// NewClientRepository creates a new ClientRepository backed by the given pool.
func NewClientRepository(pool *pgxpool.Pool, meter metric.Meter, tracer trace.Tracer) (*ClientRepository, error) {
	inst, err := newDBInstrument(meter, tracer)
	if err != nil {
		return nil, err
	}
	return &ClientRepository{pool: pool, inst: inst}, nil
}

// Create persists a new Client and populates its CreatedAt/UpdatedAt fields.
func (r *ClientRepository) Create(ctx context.Context, client *domain.Client) error {
	metaJSON, err := metadataToJSON(client.Metadata)
	if err != nil {
		return fmt.Errorf("marshal metadata: %w", err)
	}

	return r.inst.observe(ctx, "INSERT", "clients", func(ctx context.Context) error {
		err := r.pool.QueryRow(ctx,
			`INSERT INTO clients (id, display_name, status, metadata)
			 VALUES ($1, $2, $3, $4)
			 RETURNING created_at, updated_at`,
			client.ID, client.DisplayName, string(client.Status), metaJSON,
		).Scan(&client.CreatedAt, &client.UpdatedAt)
		if err != nil {
			if isUniqueViolation(err) {
				return fmt.Errorf("%w: display name %q already exists", domain.ErrConflict, client.DisplayName)
			}
			return fmt.Errorf("insert client: %w", err)
		}
		return nil
	})
}

// GetByID retrieves a single Client by primary key.
func (r *ClientRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Client, error) {
	var client *domain.Client
	err := r.inst.observe(ctx, "SELECT", "clients", func(ctx context.Context) error {
		var err error
		row := r.pool.QueryRow(ctx,
			`SELECT id, display_name, status, metadata, created_at, updated_at, deleted_at
			 FROM clients WHERE id = $1`, id,
		)
		client, err = scanClient(row)
		return err
	})
	return client, err
}

// GetProfile retrieves a Client together with its assigned roles and path rules.
// Sub-queries are individually instrumented via GetByID and dedicated helpers.
func (r *ClientRepository) GetProfile(ctx context.Context, id uuid.UUID) (*domain.ClientProfile, error) {
	client, err := r.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	roles, err := r.queryClientRoles(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("query client roles: %w", err)
	}

	rules, err := r.queryClientPathRules(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("query client path rules: %w", err)
	}

	return &domain.ClientProfile{
		Client:    *client,
		Roles:     roles,
		PathRules: rules,
	}, nil
}

// List returns a paginated list of client profiles matching the query.
func (r *ClientRepository) List(ctx context.Context, q domain.ListClientsQuery) (*domain.ClientPage, error) {
	limit := q.PageSize + 1

	useKeyset := q.Cursor != nil && !q.UsesCustomClientSort()

	var rows []domain.Client
	err := r.inst.observe(ctx, "SELECT", "clients", func(ctx context.Context) error {
		var query strings.Builder
		var args []any
		argIdx := 1

		var where []string

		if len(q.Statuses) > 0 {
			statuses := make([]string, len(q.Statuses))
			for i, s := range q.Statuses {
				statuses[i] = string(s)
			}
			where = append(where, fmt.Sprintf("status = ANY($%d)", argIdx))
			args = append(args, statuses)
			argIdx++
		}

		if q.NameQuery != "" {
			where = append(where, fmt.Sprintf("display_name ILIKE '%%' || $%d || '%%' ESCAPE '\\'", argIdx))
			args = append(args, escapeILIKEPattern(q.NameQuery))
			argIdx++
		}

		if useKeyset {
			where = append(where, fmt.Sprintf("(created_at, id) > ($%d, $%d)", argIdx, argIdx+1))
			args = append(args, q.Cursor.CreatedAt, q.Cursor.ID)
			argIdx += 2
		}

		query.WriteString(`SELECT id, display_name, status, metadata, created_at, updated_at, deleted_at
		         FROM clients`)
		if len(where) > 0 {
			query.WriteString(" WHERE ")
			query.WriteString(strings.Join(where, " AND "))
		}

		sortBy, sortDir := q.NormalizedClientSort()
		sortColumn, ok := domain.ClientSortSQLColumn(sortBy)
		if !ok {
			sortColumn = "created_at"
			sortDir = domain.ClientSortDirAsc
		}
		dirSQL := "ASC"
		if sortDir == domain.ClientSortDirDesc {
			dirSQL = "DESC"
		}
		if q.UsesCustomClientSort() {
			fmt.Fprintf(&query, " ORDER BY %s %s, id %s", sortColumn, dirSQL, dirSQL)
		} else {
			query.WriteString(" ORDER BY created_at ASC, id ASC")
		}

		if useKeyset {
			fmt.Fprintf(&query, " LIMIT $%d", argIdx)
			args = append(args, limit)
		} else {
			offset := 0
			if q.Offset != nil {
				offset = *q.Offset
			}
			fmt.Fprintf(&query, " LIMIT $%d OFFSET $%d", argIdx, argIdx+1)
			args = append(args, limit, offset)
		}

		result, err := r.pool.Query(ctx, query.String(), args...)
		if err != nil {
			return fmt.Errorf("list clients: %w", err)
		}
		defer result.Close()

		for result.Next() {
			client, err := scanClientRow(result)
			if err != nil {
				return err
			}
			rows = append(rows, *client)
		}
		return result.Err()
	})
	if err != nil {
		return nil, err
	}

	var nextCursor *domain.ClientCursor
	if len(rows) > q.PageSize {
		last := rows[q.PageSize-1]
		nextCursor = &domain.ClientCursor{CreatedAt: last.CreatedAt, ID: last.ID}
		rows = rows[:q.PageSize]
	}

	if len(rows) == 0 {
		return &domain.ClientPage{Clients: []domain.ClientProfile{}}, nil
	}

	clientIDs := make([]uuid.UUID, len(rows))
	for i, c := range rows {
		clientIDs[i] = c.ID
	}

	rolesByClient, err := r.queryRolesForClients(ctx, clientIDs)
	if err != nil {
		return nil, fmt.Errorf("query client roles: %w", err)
	}

	rulesByClient, err := r.queryPathRulesForClients(ctx, clientIDs)
	if err != nil {
		return nil, fmt.Errorf("query client path rules: %w", err)
	}

	profiles := make([]domain.ClientProfile, len(rows))
	for i, c := range rows {
		profiles[i] = domain.ClientProfile{
			Client:    c,
			Roles:     rolesByClient[c.ID],
			PathRules: rulesByClient[c.ID],
		}
		if profiles[i].Roles == nil {
			profiles[i].Roles = []domain.Role{}
		}
		if profiles[i].PathRules == nil {
			profiles[i].PathRules = []domain.PathRule{}
		}
	}

	return &domain.ClientPage{Clients: profiles, NextCursor: nextCursor}, nil
}

// Delete performs a soft-delete by locking the client row, setting status to
// "deleted", and purging associated path_rules and client_roles in a single
// transaction. The SELECT FOR UPDATE serializes with concurrent Grant/Assign
// CTEs that also lock the client row, eliminating the TOCTOU window. Separate
// statements within the transaction each get a fresh READ COMMITTED snapshot,
// ensuring that path rules committed by concurrent grants before this point
// are visible and removed.
func (r *ClientRepository) Delete(ctx context.Context, id uuid.UUID) error {
	return r.inst.observe(ctx, "UPDATE", "clients", func(ctx context.Context) error {
		tx, err := r.pool.Begin(ctx)
		if err != nil {
			return fmt.Errorf("begin delete txn: %w", err)
		}
		defer func() { _ = tx.Rollback(ctx) }()

		now := time.Now().UTC()
		tag, err := tx.Exec(ctx,
			`UPDATE clients SET status = 'deleted', deleted_at = $1, updated_at = $1
			 WHERE id = $2 AND status = 'active'`,
			now, id,
		)
		if err != nil {
			return fmt.Errorf("soft-delete client: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return domain.ErrNotFound
		}

		if _, err := tx.Exec(ctx, `DELETE FROM path_rules WHERE client_id = $1`, id); err != nil {
			return fmt.Errorf("purge path rules: %w", err)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM client_roles WHERE client_id = $1`, id); err != nil {
			return fmt.Errorf("purge client roles: %w", err)
		}

		return tx.Commit(ctx)
	})
}

// IsDisplayNameUnique returns true when no active client uses the given name.
func (r *ClientRepository) IsDisplayNameUnique(ctx context.Context, displayName string) (bool, error) {
	var count int
	err := r.inst.observe(ctx, "SELECT", "clients", func(ctx context.Context) error {
		return r.pool.QueryRow(ctx,
			`SELECT COUNT(*) FROM clients WHERE display_name = $1 AND status != 'deleted'`,
			displayName,
		).Scan(&count)
	})
	if err != nil {
		return false, fmt.Errorf("check display name uniqueness: %w", err)
	}
	return count == 0, nil
}

func (r *ClientRepository) queryClientRoles(ctx context.Context, clientID uuid.UUID) ([]domain.Role, error) {
	rolesByClient, err := r.queryRolesForClients(ctx, []uuid.UUID{clientID})
	if err != nil {
		return nil, err
	}
	roles := rolesByClient[clientID]
	if roles == nil {
		roles = []domain.Role{}
	}
	return roles, nil
}

func (r *ClientRepository) queryRolesForClients(ctx context.Context, clientIDs []uuid.UUID) (map[uuid.UUID][]domain.Role, error) {
	rolesByClient := make(map[uuid.UUID][]domain.Role)
	if len(clientIDs) == 0 {
		return rolesByClient, nil
	}

	err := r.inst.observe(ctx, "SELECT", "client_roles", func(ctx context.Context) error {
		rows, err := r.pool.Query(ctx,
			`SELECT cr.client_id, r.id, r.name, r.created_at
			 FROM roles r
			 JOIN client_roles cr ON cr.role_id = r.id
			 WHERE cr.client_id = ANY($1)
			 ORDER BY cr.client_id, r.name`, clientIDs,
		)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			var clientID uuid.UUID
			var role domain.Role
			if err := rows.Scan(&clientID, &role.ID, &role.Name, &role.CreatedAt); err != nil {
				return err
			}
			rolesByClient[clientID] = append(rolesByClient[clientID], role)
		}
		return rows.Err()
	})
	return rolesByClient, err
}

func (r *ClientRepository) queryClientPathRules(ctx context.Context, clientID uuid.UUID) ([]domain.PathRule, error) {
	rulesByClient, err := r.queryPathRulesForClients(ctx, []uuid.UUID{clientID})
	if err != nil {
		return nil, err
	}
	rules := rulesByClient[clientID]
	if rules == nil {
		rules = []domain.PathRule{}
	}
	return rules, nil
}

func (r *ClientRepository) queryPathRulesForClients(ctx context.Context, clientIDs []uuid.UUID) (map[uuid.UUID][]domain.PathRule, error) {
	rulesByClient := make(map[uuid.UUID][]domain.PathRule)
	if len(clientIDs) == 0 {
		return rulesByClient, nil
	}

	err := r.inst.observe(ctx, "SELECT", "path_rules", func(ctx context.Context) error {
		rows, err := r.pool.Query(ctx,
			`SELECT id, client_id, pattern, pattern_type, effect, created_at, created_by
			 FROM path_rules
			 WHERE client_id = ANY($1)
			 ORDER BY client_id, pattern`, clientIDs,
		)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			var pr domain.PathRule
			var pt string
			if err := rows.Scan(&pr.ID, &pr.ClientID, &pr.Pattern, &pt, &pr.Effect, &pr.CreatedAt, &pr.CreatedBy); err != nil {
				return err
			}
			pr.PatternType = domain.PatternType(pt)
			rulesByClient[pr.ClientID] = append(rulesByClient[pr.ClientID], pr)
		}
		return rows.Err()
	})
	return rulesByClient, err
}

func scanClientRow(row pgx.Row) (*domain.Client, error) {
	return scanClient(row)
}

func scanClient(row pgx.Row) (*domain.Client, error) {
	var c domain.Client
	var status string
	var metaJSON []byte

	err := row.Scan(&c.ID, &c.DisplayName, &status, &metaJSON, &c.CreatedAt, &c.UpdatedAt, &c.DeletedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("scan client: %w", err)
	}
	c.Status = domain.ClientStatus(status)

	if len(metaJSON) > 0 {
		if err := json.Unmarshal(metaJSON, &c.Metadata); err != nil {
			return nil, fmt.Errorf("unmarshal metadata: %w", err)
		}
	}
	return &c, nil
}

func metadataToJSON(m map[string]string) ([]byte, error) {
	if m == nil {
		return nil, nil
	}
	return json.Marshal(m)
}

func escapeILIKEPattern(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	s = strings.ReplaceAll(s, `_`, `\_`)
	return s
}
