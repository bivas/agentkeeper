package openbao

import (
	"errors"
	"fmt"
	"strings"

	"github.com/bivas/agentkeeper/pkg/secret"
)

// validatePathPrefix enforces the formatting rules for a non-empty
// OpenBao path prefix: it must not be empty, must not start or end with
// "/", must not contain "//", and must not contain a ".." segment
// (CISO L1 / CWE-22). Callers invoke this helper only when a prefix was
// configured — "no prefix" is a separate valid mode handled by the
// caller and is outside this helper's contract (R4-M1).
//
// This helper is the single source of truth for prefix validation; both
// Config.Validate (startup-gate) and ResolvePath (defense-in-depth at
// the call-site) route through it so future callers that construct a
// Provider without going through NewProvider(Config{...}) still fail
// closed on malformed prefixes.
func validatePathPrefix(prefix string) error {
	if prefix == "" {
		return errors.New("openbao: path_prefix must not be empty")
	}
	if strings.HasPrefix(prefix, "/") {
		return fmt.Errorf("openbao: path_prefix %q must not start with '/'", prefix)
	}
	if strings.HasSuffix(prefix, "/") {
		return fmt.Errorf("openbao: path_prefix %q must not end with '/'", prefix)
	}
	if strings.Contains(prefix, "//") {
		return fmt.Errorf("openbao: path_prefix %q must not contain '//'", prefix)
	}
	for _, seg := range strings.Split(prefix, "/") {
		if seg == ".." {
			return fmt.Errorf("openbao: path_prefix %q must not contain '..' segment", prefix)
		}
	}
	return nil
}

// ResolvePath converts a logical secret name to an OpenBao path by
// prepending the optional pathPrefix. The name is validated first using
// secret.ValidateName. When a pathPrefix is supplied it is validated
// via validatePathPrefix for defense-in-depth (R4-M1) — Config.Validate
// already gates startup, so a failure here indicates a caller that
// bypassed NewProvider. The resolved path must not start or end with
// "/" and must not contain "//".
func ResolvePath(name, pathPrefix string) (string, error) {
	if err := secret.ValidateName(name); err != nil {
		return "", err
	}

	resolved := name
	if pathPrefix != "" {
		if err := validatePathPrefix(pathPrefix); err != nil {
			return "", err
		}
		resolved = pathPrefix + "/" + name
	}

	if strings.HasPrefix(resolved, "/") {
		return "", fmt.Errorf("openbao: resolved path must not start with '/'")
	}
	if strings.Contains(resolved, "//") {
		return "", fmt.Errorf("openbao: resolved path must not contain '//'")
	}

	return resolved, nil
}
