package identity_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bivas/agentkeeper/internal/dashboard/identity"
	"github.com/bivas/agentkeeper/pkg/operator"
)

func TestSyntheticIdentity_FromDevConfig(t *testing.T) {
	dev := identity.DevConfig{
		Enabled: true,
		Name:    "Local Dev",
		Email:   "dev@localhost",
	}

	got := identity.SyntheticIdentity(dev)
	assert.Equal(t, operator.Identity{Name: "Local Dev", Email: "dev@localhost"}, got)
}

func TestValidateDevConfig_EnabledBlankName(t *testing.T) {
	cases := []struct {
		name string
		dev  identity.DevConfig
	}{
		{
			name: "blank",
			dev:  identity.DevConfig{Enabled: true, Name: ""},
		},
		{
			name: "whitespace",
			dev:  identity.DevConfig{Enabled: true, Name: "   \t  "},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := identity.ValidateDevConfig(tc.dev)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "dev.name is blank")
		})
	}
}

func TestValidateDevConfig_DisabledOrValid(t *testing.T) {
	require.NoError(t, identity.ValidateDevConfig(identity.DevConfig{Enabled: false, Name: ""}))
	require.NoError(t, identity.ValidateDevConfig(identity.DevConfig{Enabled: true, Name: "Dev Operator"}))
}
