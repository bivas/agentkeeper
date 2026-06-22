package sessions

import (
	"fmt"
	"time"
)

type groupProcessor struct {
	skipThroughClientID string
	acc                 *groupAccumulator
}

func newGroupProcessor(skipThroughClientID string) *groupProcessor {
	return &groupProcessor{skipThroughClientID: skipThroughClientID}
}

func (p *groupProcessor) feed(s DownstreamSession) (ClientSessionGroup, bool) {
	if p.skipThroughClientID != "" && s.ClientID <= p.skipThroughClientID {
		return ClientSessionGroup{}, false
	}

	if p.acc != nil && p.acc.clientID != s.ClientID {
		group, err := p.acc.finalize()
		if err != nil {
			return ClientSessionGroup{}, false
		}
		p.acc = nil
		p.acc = newGroupAccumulator(s)
		_ = p.acc.add(s)
		return group, true
	}

	if p.acc == nil {
		p.acc = newGroupAccumulator(s)
	}
	if err := p.acc.add(s); err != nil {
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
		return ClientSessionGroup{}, false
	}
	p.acc = nil
	return group, true
}

type groupAccumulator struct {
	clientID         string
	count            int
	earliestCreated  time.Time
	latestExpires    time.Time
	latestActivity   time.Time
	initialized      bool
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
	a.count++
	return nil
}

func (a *groupAccumulator) finalize() (ClientSessionGroup, error) {
	if !a.initialized || a.count == 0 {
		return ClientSessionGroup{}, fmt.Errorf("empty group")
	}
	return ClientSessionGroup{
		ClientID:          a.clientID,
		SessionCount:      a.count,
		EarliestCreatedAt: a.earliestCreated.UTC().Format(time.RFC3339),
		LatestExpiresAt:   a.latestExpires.UTC().Format(time.RFC3339),
		LatestActivityAt:  a.latestActivity.UTC().Format(time.RFC3339),
		LatestRotationAt:  a.latestActivity.UTC().Format(time.RFC3339),
	}, nil
}

func aggregateSessions(clientID string, sessions []DownstreamSession) (ClientSessionGroup, error) {
	if len(sessions) == 0 {
		return ClientSessionGroup{}, fmt.Errorf("no sessions")
	}
	acc := newGroupAccumulator(sessions[0])
	acc.clientID = clientID
	for _, s := range sessions {
		if err := acc.add(s); err != nil {
			return ClientSessionGroup{}, err
		}
	}
	return acc.finalize()
}
