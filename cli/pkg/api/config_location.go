package api

import (
	"fmt"
	"os"
	"path/filepath"
)

const (
	// ConfigDirName is the folder inside the user's config directory that holds the exporter's files.
	ConfigDirName = "mitti-exporter"
	// ConfigFileName is the config file name.
	ConfigFileName = "mitti-exporter.yaml"
	// LegacyConfigFileName is the pre-rebrand config file name.
	LegacyConfigFileName = "safetyculture-exporter.yaml"
)

// DefaultConfigDir returns the per-user directory the config file lives in by default,
// which is <os.UserConfigDir()>/mitti-exporter. It keeps the access token out of the working
// directory, where it could be committed by accident.
func DefaultConfigDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolving the user config directory: %w", err)
	}
	return filepath.Join(base, ConfigDirName), nil
}

// MigrateLegacyConfig moves a config file that an earlier version left in legacyDir (the working
// directory) into dir. It does nothing when dir already holds a config file or legacyDir holds none.
// The file is written to dir with owner-only permissions under the current file name, and the
// original is removed so that no plaintext copy of the token stays behind. It returns the path the
// file was moved from, or "" when nothing was migrated.
func MigrateLegacyConfig(dir, legacyDir string) (string, error) {
	for _, name := range []string{ConfigFileName, LegacyConfigFileName} {
		if isRegularFile(filepath.Join(dir, name)) {
			return "", nil
		}
	}

	for _, name := range []string{ConfigFileName, LegacyConfigFileName} {
		src := filepath.Join(legacyDir, name)
		if !isRegularFile(src) {
			continue
		}

		data, err := os.ReadFile(src)
		if err != nil {
			return "", fmt.Errorf("reading %s: %w", src, err)
		}
		if err := os.MkdirAll(dir, 0700); err != nil {
			return "", fmt.Errorf("creating %s: %w", dir, err)
		}
		if err := writeOwnerOnlyFile(filepath.Join(dir, ConfigFileName), data); err != nil {
			return "", fmt.Errorf("writing %s: %w", filepath.Join(dir, ConfigFileName), err)
		}
		if err := os.Remove(src); err != nil {
			return src, fmt.Errorf("copied the config file but could not remove %s: %w", src, err)
		}
		return src, nil
	}

	return "", nil
}

// isRegularFile reports whether path exists and is a file once symbolic links are followed.
func isRegularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}
