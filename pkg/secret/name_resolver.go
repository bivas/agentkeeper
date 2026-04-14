package secret

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// nameResolver maps a logical secret name to an absolute file path.
type nameResolver interface {
	Resolve(name string) (string, error)
}

type explicitMapResolver struct {
	baseDir  string
	mappings map[string]string
}

func newExplicitMapResolver(baseDir string, mappings map[string]string) (*explicitMapResolver, error) {
	absBase, err := filepath.Abs(baseDir)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrBaseDirInaccessible, err)
	}
	resolved, err := filepath.EvalSymlinks(absBase)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrBaseDirInaccessible, err)
	}
	absBase = resolved
	for name, relPath := range mappings {
		absPath := filepath.Join(absBase, relPath)
		if !isContained(absBase, absPath) {
			return nil, fmt.Errorf("%w: mapping %q resolves outside base directory", ErrPathTraversal, name)
		}
	}
	return &explicitMapResolver{baseDir: absBase, mappings: mappings}, nil
}

func (r *explicitMapResolver) Resolve(name string) (string, error) {
	relPath, ok := r.mappings[name]
	if !ok {
		return "", fmt.Errorf("%w: no mapping for %q", ErrNotFound, name)
	}
	absPath := filepath.Join(r.baseDir, relPath)
	resolved, err := filepath.EvalSymlinks(absPath)
	if err != nil {
		if !isNotExist(err) {
			return "", fmt.Errorf("%w: failed to evaluate symlinks: %v", ErrPathTraversal, err)
		}
		resolved = absPath
	}
	if !isContained(r.baseDir, resolved) {
		return "", fmt.Errorf("%w: resolved path escapes base directory", ErrPathTraversal)
	}
	return resolved, nil
}

type conventionResolver struct {
	baseDir string
}

func newConventionResolver(baseDir string) (*conventionResolver, error) {
	absBase, err := filepath.Abs(baseDir)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrBaseDirInaccessible, err)
	}
	resolved, err := filepath.EvalSymlinks(absBase)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrBaseDirInaccessible, err)
	}
	return &conventionResolver{baseDir: resolved}, nil
}

func (r *conventionResolver) Resolve(name string) (string, error) {
	absPath := filepath.Join(r.baseDir, name)
	resolved, err := filepath.EvalSymlinks(absPath)
	if err != nil {
		if isNotExist(err) {
			resolved = absPath
		} else {
			return "", fmt.Errorf("%w: failed to evaluate symlinks: %v", ErrPathTraversal, err)
		}
	}
	if !isContained(r.baseDir, resolved) {
		return "", fmt.Errorf("%w: resolved path escapes base directory", ErrPathTraversal)
	}
	return resolved, nil
}

func isContained(baseDir, target string) bool {
	rel, err := filepath.Rel(baseDir, target)
	if err != nil {
		return false
	}
	return !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && rel != ".."
}

func isNotExist(err error) bool {
	return errors.Is(err, os.ErrNotExist)
}
