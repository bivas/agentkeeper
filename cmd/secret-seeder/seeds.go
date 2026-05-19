package main

import (
	"encoding/base64"
	"fmt"
	"os"

	"gopkg.in/yaml.v3"

	"github.com/bivas/agentkeeper/pkg/secret"
)

const maxValueSize = 64 * 1024 // 64 KiB per contracts/seeds-yaml-schema.md

// SeedSpec is the top-level YAML document parsed from the seeds file.
type SeedSpec struct {
	Seeds []SeedEntry `yaml:"seeds"`
}

// SeedEntry represents one secret to write to the broker's PVC.
type SeedEntry struct {
	Path        string `yaml:"path"`
	Value       string `yaml:"value"`
	ValueBase64 string `yaml:"value_base64"`
}

// ResolvedValue returns the decoded byte slice for this entry.
// The caller must ensure the entry has been validated before calling this.
func (e SeedEntry) ResolvedValue() ([]byte, error) {
	if e.ValueBase64 != "" {
		return base64.StdEncoding.DecodeString(e.ValueBase64)
	}
	return []byte(e.Value), nil
}

// LoadSeeds reads the seeds YAML file at path, parses it as a SeedSpec, and
// validates all entries. Returns a validated SeedSpec or an error whose
// message contains one of the documented error codes:
// EMPTY_SEED_LIST, DUPLICATE_PATH, INVALID_PATH, MISSING_VALUE,
// BOTH_VALUES, INVALID_BASE64, VALUE_TOO_LARGE.
func LoadSeeds(path string) (*SeedSpec, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading seeds file %q: %w", path, err)
	}

	var spec SeedSpec
	if err := yaml.Unmarshal(data, &spec); err != nil {
		return nil, fmt.Errorf("parsing seeds file %q: %w", path, err)
	}

	if err := validateSeeds(&spec); err != nil {
		return nil, err
	}

	return &spec, nil
}

func validateSeeds(spec *SeedSpec) error {
	if len(spec.Seeds) == 0 {
		return fmt.Errorf("EMPTY_SEED_LIST: seeds list must contain at least one entry")
	}

	seen := make(map[string]struct{}, len(spec.Seeds))
	for i, entry := range spec.Seeds {
		if err := validateEntry(i, entry); err != nil {
			return err
		}
		if _, exists := seen[entry.Path]; exists {
			return fmt.Errorf("DUPLICATE_PATH: path %q appears more than once in seeds list", entry.Path)
		}
		seen[entry.Path] = struct{}{}
	}

	return nil
}

func validateEntry(idx int, entry SeedEntry) error {
	if err := secret.ValidateName(entry.Path); err != nil {
		return fmt.Errorf("INVALID_PATH: entry[%d] path %q: %w", idx, entry.Path, err)
	}

	if entry.Value == "" && entry.ValueBase64 == "" {
		return fmt.Errorf("MISSING_VALUE: entry[%d] path %q must have exactly one of value or value_base64", idx, entry.Path)
	}
	if entry.Value != "" && entry.ValueBase64 != "" {
		return fmt.Errorf("BOTH_VALUES: entry[%d] path %q must have exactly one of value or value_base64, not both", idx, entry.Path)
	}

	if entry.ValueBase64 != "" {
		decoded, err := base64.StdEncoding.DecodeString(entry.ValueBase64)
		if err != nil {
			return fmt.Errorf("INVALID_BASE64: entry[%d] path %q: %w", idx, entry.Path, err)
		}
		if len(decoded) > maxValueSize {
			return fmt.Errorf("VALUE_TOO_LARGE: entry[%d] path %q: decoded size %d exceeds %d bytes", idx, entry.Path, len(decoded), maxValueSize)
		}
		return nil
	}

	if len(entry.Value) > maxValueSize {
		return fmt.Errorf("VALUE_TOO_LARGE: entry[%d] path %q: value size %d exceeds %d bytes", idx, entry.Path, len(entry.Value), maxValueSize)
	}

	return nil
}
