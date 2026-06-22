package identity

import (
	"fmt"
	"strings"

	"go.uber.org/zap"

	"github.com/bivas/agentkeeper/pkg/operator"
)

// DevOperatorAnnouncementMessage is the warn-level log line emitted once at startup
// when relaxed dev-operator mode is enabled (SC-006).
const DevOperatorAnnouncementMessage = "relaxed dev-operator mode enabled; identity-less requests use synthetic operator"

// ValidateDevConfig returns an error when dev is enabled but name is blank or whitespace-only.
func ValidateDevConfig(dev DevConfig) error {
	if dev.Enabled && strings.TrimSpace(dev.Name) == "" {
		return fmt.Errorf("dev operator enabled but operator.dev.name is blank")
	}
	return nil
}

// SyntheticIdentity builds the operator identity injected when dev mode is enabled
// and no usable proxy identity is present.
func SyntheticIdentity(dev DevConfig) operator.Identity {
	return operator.Identity{
		Name:  dev.Name,
		Email: dev.Email,
	}
}

// AnnounceDevOperator logs a one-time warn announcing relaxed dev-operator mode.
func AnnounceDevOperator(logger *zap.Logger, dev DevConfig) {
	if !dev.Enabled {
		return
	}
	logger.Warn(DevOperatorAnnouncementMessage,
		zap.String("operator_name", dev.Name),
	)
}
