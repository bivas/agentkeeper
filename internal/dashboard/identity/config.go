// Package identity implements inbound operator-identity extraction and enforcement
// for the dashboard BFF and future BFF slices.
package identity

// Config holds inbound operator identity middleware settings.
type Config struct {
	NameHeader  string
	EmailHeader string
	Dev         DevConfig
}

// DevConfig holds the opt-in development-operator settings (used in US3).
type DevConfig struct {
	Enabled bool
	Name    string
	Email   string
}
