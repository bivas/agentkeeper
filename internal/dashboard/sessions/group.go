package sessions

import (
	"fmt"
	"time"

	"go.uber.org/zap"
)

type groupProcessor struct {
	skipThroughClientID string
	acc                 *groupAccumulator
	logger              *zap.Logger
}

func newGroupProcessor(skipThroughClientID string, logger *zap.Logger) *groupProcessor {
	if logger == nil {
		logger = zap.NewNop()
	}
	return &groupProcessor{skipThroughClientID: skipThroughClientID, logger: logger}
}

// logDroppedGroup makes an otherwise-silent accumulator failure (a malformed
// downstream timestamp) observable instead of vanishing the client's group
// from the page with no signal.
func (p *groupProcessor) logDroppedGroup(clientID string, err error) {
	p.logger.Warn("dashboard.sessions.group_dropped",
		zap.String("client_id", clientID),
		zap.Error(err),
	)
}

func (p *groupProcessor) feed(s DownstreamSession) (ClientSessionGroup, bool) {
	if p.skipThroughClientID != "" && s.ClientID <= p.skipThroughClientID {
		return ClientSessionGroup{}, false
	}

	if p.acc != nil && p.acc.clientID != s.ClientID {
		group, err := p.acc.finalize()
		if err != nil {
			p.logDroppedGroup(p.acc.clientID, err)
			return ClientSessionGroup{}, false
		}
		p.acc = nil
		p.acc = newGroupAccumulator(s)
		if err := p.acc.add(s); err != nil {
			p.logDroppedGroup(s.ClientID, err)
		}
		return group, true
	}

	if p.acc == nil {
		p.acc = newGroupAccumulator(s)
	}
	if err := p.acc.add(s); err != nil {
		p.logDroppedGroup(s.ClientID, err)
		return ClientSessionGroup{}, false
	}
	return ClientSessionGroup{}, false
}

func (p *groupProcessor) finalize() (ClientSessionGroup, bool) {
	if p.acc == nil {
		return ClientSessionGroup{}, false
	}
	group, err := p.acc.finalize()
	if err != nil {
		p.logDroppedGroup(p.acc.clientID, err)
		return ClientSessionGroup{}, false
	}
	p.acc = nil
	return group, true
}

type groupAccumulator struct {
	clientID        string
	count           int
	earliestCreated time.Time
	latestExpires   time.Time
	latestActivity  time.Time
	latestRotation  time.Time
	seenRotation    bool
	initialized     bool
}

func newGroupAccumulator(first DownstreamSession) *groupAccumulator {
	return &groupAccumulator{clientID: first.ClientID}
}

func (a *groupAccumulator) add(s DownstreamSession) error {
	created, err := time.Parse(time.RFC3339, s.CreatedAt)
	if err != nil {
		return fmt.Errorf("parse createdAt: %w", err)
	}
	expires, err := time.Parse(time.RFC3339, s.ExpiresAt)
	if err != nil {
		return fmt.Errorf("parse expiresAt: %w", err)
	}
	activity, err := time.Parse(time.RFC3339, s.LastActivityAt)
	if err != nil {
		return fmt.Errorf("parse lastActivityAt: %w", err)
	}

	if !a.initialized {
		a.earliestCreated = created
		a.latestExpires = expires
		a.latestActivity = activity
		a.initialized = true
	} else {
		if created.Before(a.earliestCreated) {
			a.earliestCreated = created
		}
		if expires.After(a.latestExpires) {
			a.latestExpires = expires
		}
		if activity.After(a.latestActivity) {
			a.latestActivity = activity
		}
	}
	if s.RotatedAt != nil && *s.RotatedAt != "" {
		rotated, err := time.Parse(time.RFC3339, *s.RotatedAt)
		if err != nil {
			return fmt.Errorf("parse rotatedAt: %w", err)
		}
		if !a.seenRotation || rotated.After(a.latestRotation) {
			a.latestRotation = rotated
			a.seenRotation = true
		}
	}
	a.count++
	return nil
}

func (a *groupAccumulator) finalize() (ClientSessionGroup, error) {
	if !a.initialized || a.count == 0 {
		return ClientSessionGroup{}, fmt.Errorf("empty group")
	}
	latestRotationAt := ""
	if a.seenRotation {
		latestRotationAt = a.latestRotation.UTC().Format(time.RFC3339)
	}
	return ClientSessionGroup{
		ClientID:          a.clientID,
		SessionCount:      a.count,
		EarliestCreatedAt: a.earliestCreated.UTC().Format(time.RFC3339),
		LatestExpiresAt:   a.latestExpires.UTC().Format(time.RFC3339),
		LatestActivityAt:  a.latestActivity.UTC().Format(time.RFC3339),
		LatestRotationAt:  latestRotationAt,
	}, nil
}
