package secret

import (
	"fmt"
	"strings"
)

const maxNameLength = 256

// ValidateName checks whether name is a valid logical secret name.
// Rules: non-empty, max 256 chars, allowed chars [a-zA-Z0-9/_.-],
// no ".." sequences, no leading/trailing "/", no consecutive "//".
func ValidateName(name string) error {
	if name == "" {
		return fmt.Errorf("%w: name must not be empty", ErrInvalidName)
	}
	if len(name) > maxNameLength {
		return fmt.Errorf("%w: name exceeds %d characters", ErrInvalidName, maxNameLength)
	}
	if strings.Contains(name, "..") {
		return fmt.Errorf("%w: name must not contain '..'", ErrInvalidName)
	}
	if name[0] == '/' {
		return fmt.Errorf("%w: name must not start with '/'", ErrInvalidName)
	}
	if name[len(name)-1] == '/' {
		return fmt.Errorf("%w: name must not end with '/'", ErrInvalidName)
	}
	if strings.Contains(name, "//") {
		return fmt.Errorf("%w: name must not contain consecutive slashes", ErrInvalidName)
	}
	for i := 0; i < len(name); i++ {
		if !isAllowedNameChar(name[i]) {
			return fmt.Errorf("%w: invalid character %q at position %d", ErrInvalidName, name[i], i)
		}
	}
	return nil
}

func isAllowedNameChar(c byte) bool {
	return (c >= 'a' && c <= 'z') ||
		(c >= 'A' && c <= 'Z') ||
		(c >= '0' && c <= '9') ||
		c == '/' || c == '_' || c == '-' || c == '.'
}
