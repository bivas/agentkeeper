package openbao

import (
	"fmt"
	"strings"

	"github.com/bivas/agentkeeper/pkg/secret"
)

// ResolvePath converts a logical secret name to an OpenBao path by
// prepending the optional pathPrefix. The name is validated first using
// secret.ValidateName. The resolved path must not start or end with "/"
// and must not contain "//".
func ResolvePath(name, pathPrefix string) (string, error) {
	if err := secret.ValidateName(name); err != nil {
		return "", err
	}

	resolved := name
	if pathPrefix != "" {
		if strings.HasSuffix(pathPrefix, "/") {
			return "", fmt.Errorf("openbao: path prefix must not end with '/'")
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
