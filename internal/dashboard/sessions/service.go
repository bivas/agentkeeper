package sessions

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/bivas/agentkeeper/pkg/audit"
	"github.com/bivas/agentkeeper/pkg/operator"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

var validStatuses = map[string]struct{}{
	"active":  {},
	"expired": {},
	"revoked": {},
}

// ServiceConfig holds grouped-read defaults and downstream paging bounds.
type ServiceConfig struct {
	DefaultWindow       time.Duration
	DefaultGroupLimit   int
	MaxGroupLimit       int
	DownstreamPageLimit int
}

// ServiceDeps wires the sessions slice application service.
type ServiceDeps struct {
	Lister  SessionLister
	Revoker SessionRevoker
	Namer   ClientNamer
	Auditor audit.Auditor
	Logger  *zap.Logger
	Config  ServiceConfig
	Now     func() time.Time
}

// Service is the sessions slice application service.
type Service struct {
	lister  SessionLister
	revoker SessionRevoker
	namer   ClientNamer
	audit   *RevokeAuditor
	logger  *zap.Logger
	cfg     ServiceConfig
	now     func() time.Time
}

// NewService constructs a Service from deps.
func NewService(deps ServiceDeps) *Service {
	now := deps.Now
	if now == nil {
		now = time.Now
	}
	logger := deps.Logger
	if logger == nil {
		logger = zap.NewNop()
	}
	return &Service{
		lister:  deps.Lister,
		revoker: deps.Revoker,
		namer:   deps.Namer,
		audit:   NewRevokeAuditor(deps.Auditor, deps.Logger),
		logger:  logger,
		cfg:     deps.Config,
		now:     now,
	}
}

// GroupedReadInput is the resolved grouped-read request.
type GroupedReadInput struct {
	Start     string
	End       string
	Status    []string
	ClientID  string
	Limit     *int
	Cursor    string
	RequestID string
}

type resolvedGroupedRead struct {
	window      WindowBounds
	status      []string
	clientID    string
	groupLimit  int
	groupCursor *GroupCursor
}

// GroupedRead aggregates downstream sessions into complete client groups.
func (s *Service) GroupedRead(ctx context.Context, in GroupedReadInput) (GroupedSessionsPage, error) {
	resolved, err := s.resolveGroupedRead(in)
	if err != nil {
		return GroupedSessionsPage{}, err
	}

	skipThrough := ""
	downstreamCursor := ""
	if resolved.groupCursor != nil {
		skipThrough = resolved.groupCursor.LastEmittedClientID
		downstreamCursor = resolved.groupCursor.DownstreamCursor
	}

	proc := newGroupProcessor(skipThrough, s.logger)
	groups := make([]ClientSessionGroup, 0, resolved.groupLimit)

	for len(groups) < resolved.groupLimit {
		pageStartCursor := downstreamCursor
		page, err := s.lister.List(ctx, ListParams{
			Start:     resolved.window.Start.Format(time.RFC3339),
			End:       resolved.window.End.Format(time.RFC3339),
			Status:    resolved.status,
			ClientID:  resolved.clientID,
			Limit:     s.cfg.DownstreamPageLimit,
			Cursor:    downstreamCursor,
			RequestID: in.RequestID,
		})
		if err != nil {
			return GroupedSessionsPage{}, mapListerError(err)
		}

		for _, session := range page.Sessions {
			if group, ok := proc.feed(session); ok {
				groups = append(groups, group)
				if len(groups) >= resolved.groupLimit {
					nextCursor, encErr := encodeResumeCursor(resolved, pageStartCursor, groups[len(groups)-1].ClientID)
					if encErr != nil {
						return GroupedSessionsPage{}, encErr
					}
					return s.attachNames(ctx, GroupedSessionsPage{Groups: groups, NextCursor: nextCursor})
				}
			}
		}

		if page.NextCursor == "" {
			if group, ok := proc.finalize(); ok {
				groups = append(groups, group)
			}
			return s.attachNames(ctx, GroupedSessionsPage{Groups: groups, NextCursor: ""})
		}

		downstreamCursor = page.NextCursor
	}

	return s.attachNames(ctx, GroupedSessionsPage{Groups: groups, NextCursor: ""})
}

// FlatReadInput is the resolved flat per-client session-list request
// (contracts/sessions-consumption.md §2).
type FlatReadInput struct {
	ClientID  string
	Start     string
	End       string
	Status    []string
	Limit     *int
	Cursor    string
	RequestID string
}

// FlatRead returns the individual (ungrouped) sessions for one client, passing the
// downstream cursor straight through (no aggregation). Read-only; emits no audit event,
// matching GroupedRead (FR-008).
func (s *Service) FlatRead(ctx context.Context, in FlatReadInput) (ClientSessionsPage, error) {
	clientID := strings.TrimSpace(in.ClientID)
	if clientID == "" {
		return ClientSessionsPage{}, NewValidationError(FieldError{Field: "client_id", Message: "is required"})
	}
	if _, err := uuid.Parse(clientID); err != nil {
		return ClientSessionsPage{}, NewValidationError(FieldError{Field: "client_id", Message: "must be a valid UUID"})
	}

	now := s.now().UTC()
	start := now.Add(-s.cfg.DefaultWindow)
	end := now
	status := []string{"active"}

	if in.Start != "" {
		parsed, err := time.Parse(time.RFC3339, in.Start)
		if err != nil {
			return ClientSessionsPage{}, NewValidationError(FieldError{Field: "start", Message: "must be a valid RFC 3339 timestamp"})
		}
		start = parsed.UTC()
	}
	if in.End != "" {
		parsed, err := time.Parse(time.RFC3339, in.End)
		if err != nil {
			return ClientSessionsPage{}, NewValidationError(FieldError{Field: "end", Message: "must be a valid RFC 3339 timestamp"})
		}
		end = parsed.UTC()
	}
	if end.Before(start) {
		return ClientSessionsPage{}, NewValidationError(FieldError{Field: "end", Message: "must not be before start"})
	}
	if end.Sub(start) > maxSessionListWindow {
		return ClientSessionsPage{}, NewValidationError(FieldError{Field: "end", Message: "window must not exceed 7 days"})
	}

	if len(in.Status) > 0 {
		status = make([]string, 0, len(in.Status))
		for _, st := range in.Status {
			if _, ok := validStatuses[st]; !ok {
				return ClientSessionsPage{}, NewValidationError(FieldError{Field: "status", Message: "must be one of: active, expired, revoked"})
			}
			status = append(status, st)
		}
	}

	limit, err := resolveGroupLimit(in.Limit, s.cfg.DefaultGroupLimit, s.cfg.MaxGroupLimit)
	if err != nil {
		return ClientSessionsPage{}, err
	}

	page, err := s.lister.List(ctx, ListParams{
		Start:     start.Format(time.RFC3339),
		End:       end.Format(time.RFC3339),
		Status:    status,
		ClientID:  clientID,
		Limit:     limit,
		Cursor:    in.Cursor,
		RequestID: in.RequestID,
	})
	if err != nil {
		return ClientSessionsPage{}, mapListerError(err)
	}

	items := make([]ClientSessionItem, len(page.Sessions))
	for i, sess := range page.Sessions {
		items[i] = ClientSessionItem{
			SessionID:      sess.SessionID,
			ClientID:       sess.ClientID,
			Status:         sess.Status,
			CreatedAt:      sess.CreatedAt,
			ExpiresAt:      sess.ExpiresAt,
			LastActivityAt: sess.LastActivityAt,
			APIKeyPrefix:   sess.APIKeyPrefix,
		}
	}

	return ClientSessionsPage{Sessions: items, NextCursor: page.NextCursor}, nil
}

func encodeResumeCursor(resolved resolvedGroupedRead, downstreamCursor, lastEmitted string) (string, error) {
	return EncodeGroupCursor(GroupCursor{
		DownstreamCursor:    downstreamCursor,
		LastEmittedClientID: lastEmitted,
		Window:              resolved.window,
		Filters: PinnedFilters{
			Status:   resolved.status,
			ClientID: resolved.clientID,
		},
	})
}

func (s *Service) attachNames(ctx context.Context, page GroupedSessionsPage) (GroupedSessionsPage, error) {
	if len(page.Groups) == 0 || s.namer == nil {
		for i := range page.Groups {
			if page.Groups[i].ClientName == "" {
				page.Groups[i].ClientName = page.Groups[i].ClientID
			}
		}
		return page, nil
	}

	ids := make([]uuid.UUID, 0, len(page.Groups))
	for _, g := range page.Groups {
		id, err := uuid.Parse(g.ClientID)
		if err != nil {
			continue
		}
		ids = append(ids, id)
	}

	names, err := s.namer.Names(ctx, ids)
	if err != nil || len(names) == 0 {
		for i := range page.Groups {
			page.Groups[i].ClientName = page.Groups[i].ClientID
		}
		return page, nil
	}

	for i := range page.Groups {
		id, parseErr := uuid.Parse(page.Groups[i].ClientID)
		if parseErr != nil {
			page.Groups[i].ClientName = page.Groups[i].ClientID
			continue
		}
		if name, ok := names[id]; ok && name != "" {
			page.Groups[i].ClientName = name
		} else {
			page.Groups[i].ClientName = page.Groups[i].ClientID
		}
	}
	return page, nil
}

func (s *Service) resolveGroupedRead(in GroupedReadInput) (resolvedGroupedRead, error) {
	if in.Cursor != "" {
		gc, err := DecodeGroupCursor(in.Cursor)
		if err != nil {
			return resolvedGroupedRead{}, err
		}
		limit, err := resolveGroupLimit(in.Limit, s.cfg.DefaultGroupLimit, s.cfg.MaxGroupLimit)
		if err != nil {
			return resolvedGroupedRead{}, err
		}
		return resolvedGroupedRead{
			window:      gc.Window,
			status:      gc.Filters.Status,
			clientID:    gc.Filters.ClientID,
			groupLimit:  limit,
			groupCursor: &gc,
		}, nil
	}

	now := s.now().UTC()
	start := now.Add(-s.cfg.DefaultWindow)
	end := now
	status := []string{"active"}

	if in.Start != "" {
		parsed, err := time.Parse(time.RFC3339, in.Start)
		if err != nil {
			return resolvedGroupedRead{}, NewValidationError(FieldError{Field: "start", Message: "must be a valid RFC 3339 timestamp"})
		}
		start = parsed.UTC()
	}
	if in.End != "" {
		parsed, err := time.Parse(time.RFC3339, in.End)
		if err != nil {
			return resolvedGroupedRead{}, NewValidationError(FieldError{Field: "end", Message: "must be a valid RFC 3339 timestamp"})
		}
		end = parsed.UTC()
	}
	if end.Before(start) {
		return resolvedGroupedRead{}, NewValidationError(FieldError{Field: "end", Message: "must not be before start"})
	}
	if end.Sub(start) > maxSessionListWindow {
		return resolvedGroupedRead{}, NewValidationError(FieldError{Field: "end", Message: "window must not exceed 7 days"})
	}

	if len(in.Status) > 0 {
		status = make([]string, 0, len(in.Status))
		for _, st := range in.Status {
			if _, ok := validStatuses[st]; !ok {
				return resolvedGroupedRead{}, NewValidationError(FieldError{Field: "status", Message: "must be one of: active, expired, revoked"})
			}
			status = append(status, st)
		}
	}

	clientID := strings.TrimSpace(in.ClientID)
	if clientID != "" {
		if _, err := uuid.Parse(clientID); err != nil {
			return resolvedGroupedRead{}, NewValidationError(FieldError{Field: "client_id", Message: "must be a valid UUID"})
		}
	}

	limit, err := resolveGroupLimit(in.Limit, s.cfg.DefaultGroupLimit, s.cfg.MaxGroupLimit)
	if err != nil {
		return resolvedGroupedRead{}, err
	}

	return resolvedGroupedRead{
		window:     WindowBounds{Start: start, End: end},
		status:     status,
		clientID:   clientID,
		groupLimit: limit,
	}, nil
}

func resolveGroupLimit(limit *int, defaultLimit, maxLimit int) (int, error) {
	if limit == nil {
		return defaultLimit, nil
	}
	if err := validateGroupLimit(*limit, maxLimit); err != nil {
		return 0, err
	}
	return *limit, nil
}

func validateGroupLimit(limit, maxAllowed int) error {
	if limit < 1 || limit > maxAllowed {
		return NewValidationError(FieldError{Field: "limit", Message: fmt.Sprintf("must be between 1 and %d", maxAllowed)})
	}
	return nil
}

func mapListerError(err error) error {
	if IsValidationError(err) || IsUpstreamError(err) {
		return err
	}

	var de *DownstreamError
	if errors.As(err, &de) {
		return &UpstreamError{
			Code:       de.Code,
			StatusCode: http.StatusBadGateway,
			Message:    "Downstream session list failed",
		}
	}

	if errors.Is(err, ErrDownstreamTransport) {
		if errors.Is(err, context.DeadlineExceeded) {
			return &UpstreamError{Code: "gateway_timeout", StatusCode: http.StatusGatewayTimeout, Message: "Downstream call exceeded the deadline"}
		}
		var netErr net.Error
		if errors.As(err, &netErr) && netErr.Timeout() {
			return &UpstreamError{Code: "gateway_timeout", StatusCode: http.StatusGatewayTimeout, Message: "Downstream call exceeded the deadline"}
		}
		return &UpstreamError{Code: "upstream_error", StatusCode: http.StatusBadGateway, Message: "Downstream session list failed"}
	}

	return &UpstreamError{Code: "upstream_error", StatusCode: http.StatusBadGateway, Message: "Downstream session list failed"}
}

// RevokeInput is the resolved revoke request.
type RevokeInput struct {
	SessionID string
	RequestID string
}

// Revoke fans out to session-manager, emits operator-intent audit per R7, and maps the outcome.
func (s *Service) Revoke(ctx context.Context, in RevokeInput) (RevokeResponse, error) {
	sessionID, err := uuid.Parse(strings.TrimSpace(in.SessionID))
	if err != nil {
		return RevokeResponse{}, NewValidationError(FieldError{
			Field:   "sessionId",
			Message: "must be a valid UUID",
		})
	}

	if s.revoker == nil {
		return RevokeResponse{}, &UpstreamError{
			Code:       "upstream_error",
			StatusCode: http.StatusBadGateway,
			Message:    "Downstream revoke failed",
		}
	}

	correlationID := resolveCorrelationID(in.RequestID)

	id, _ := operatorFromContext(ctx)
	outcome, callErr := s.revoker.Revoke(ctx, sessionID, id, correlationID)
	if callErr != nil {
		upstreamErr := mapRevokerError(callErr)
		emitOutcome := RevokeOutcome{
			SessionID: sessionID.String(),
			Outcome:   RevokeResultUpstreamError,
		}
		// Only record downstream_status when an actual HTTP response was received;
		// pure transport failures (timeout, connection refused) have no HTTP status.
		var de *DownstreamError
		if errors.As(callErr, &de) {
			emitOutcome.DownstreamStatus = de.StatusCode
		}
		_ = s.audit.EmitIfRequired(ctx, sessionID.String(), correlationID, emitOutcome)
		return RevokeResponse{}, upstreamErr
	}

	if err := s.audit.EmitIfRequired(ctx, sessionID.String(), correlationID, outcome); err != nil {
		return RevokeResponse{}, &UpstreamError{
			Code:       "upstream_error",
			StatusCode: http.StatusBadGateway,
			Message:    "Downstream revoke failed",
		}
	}

	switch outcome.Outcome {
	case RevokeResultSuccess:
		return RevokeResponse{
			SessionID: outcome.SessionID,
			Status:    outcome.Status,
		}, nil
	case RevokeResultNotFound:
		return RevokeResponse{}, &NotFoundError{
			Code:    "not_found",
			Message: "Resource not found",
		}
	case RevokeResultUpstreamError:
		return RevokeResponse{}, mapRevokeOutcomeError(outcome)
	case RevokeResultInvalid:
		return RevokeResponse{}, NewValidationError(FieldError{
			Field:   "sessionId",
			Message: "must be a valid UUID",
		})
	default:
		return RevokeResponse{}, &UpstreamError{
			Code:       "upstream_error",
			StatusCode: http.StatusBadGateway,
			Message:    "Downstream revoke failed",
		}
	}
}

func resolveCorrelationID(requestID string) string {
	if requestID != "" {
		return requestID
	}
	return uuid.New().String()
}

func operatorFromContext(ctx context.Context) (operator.Identity, bool) {
	return operator.FromContext(ctx)
}

func mapRevokeOutcomeError(outcome RevokeOutcome) error {
	status := http.StatusBadGateway
	if outcome.DownstreamStatus == http.StatusGatewayTimeout {
		status = http.StatusGatewayTimeout
	}
	message := "Downstream revoke failed"
	if status == http.StatusGatewayTimeout {
		message = "Downstream call exceeded the deadline"
	}
	return &UpstreamError{
		Code:       upstreamErrorCode(status),
		StatusCode: status,
		Message:    message,
	}
}

func mapRevokerError(err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return &UpstreamError{
			Code:       "gateway_timeout",
			StatusCode: http.StatusGatewayTimeout,
			Message:    "Downstream call exceeded the deadline",
		}
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return &UpstreamError{
			Code:       "gateway_timeout",
			StatusCode: http.StatusGatewayTimeout,
			Message:    "Downstream call exceeded the deadline",
		}
	}
	if errors.Is(err, ErrDownstreamTransport) {
		return &UpstreamError{
			Code:       "upstream_error",
			StatusCode: http.StatusBadGateway,
			Message:    "Downstream revoke failed",
		}
	}
	var de *DownstreamError
	if errors.As(err, &de) {
		return &UpstreamError{
			Code:       de.Code,
			StatusCode: http.StatusBadGateway,
			Message:    "Downstream revoke failed",
		}
	}
	return &UpstreamError{
		Code:       "upstream_error",
		StatusCode: http.StatusBadGateway,
		Message:    "Downstream revoke failed",
	}
}

func upstreamErrorCode(status int) string {
	if status == http.StatusGatewayTimeout {
		return "gateway_timeout"
	}
	return "upstream_error"
}
