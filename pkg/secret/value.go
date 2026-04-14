package secret

// SecretValue is the normalized response from a read operation.
type SecretValue struct { //nolint:revive // name prescribed by spec contract
	Data     []byte
	Version  string
	Metadata map[string]string
}

// HealthStatus is a structured health report for the provider.
type HealthStatus struct {
	Healthy bool
	Reason  string
}
