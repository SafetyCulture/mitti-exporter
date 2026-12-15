package api_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/SafetyCulture/mitti-exporter/pkg/api"
)

func TestConfigurationManager_SaveConfiguration_should_write_owner_only_file(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX file modes are not enforced on Windows")
	}

	dir := t.TempDir()
	cm := api.NewConfigurationManager(dir, "mitti-exporter.yaml")
	cm.Configuration.AccessToken = "access-token"
	require.NoError(t, cm.SaveConfiguration())

	info, err := os.Stat(filepath.Join(dir, "mitti-exporter.yaml"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0600), info.Mode().Perm())
}

func TestConfigurationManager_SaveConfiguration_should_tighten_existing_world_readable_file(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX file modes are not enforced on Windows")
	}

	dir := t.TempDir()
	path := filepath.Join(dir, "mitti-exporter.yaml")
	require.NoError(t, os.WriteFile(path, []byte("access_token: old"), 0o666))
	// the umask can strip bits from the mode passed to WriteFile, so set the mode explicitly
	require.NoError(t, os.Chmod(path, 0o666))

	cm := api.NewConfigurationManager(dir, "mitti-exporter.yaml")
	cm.Configuration.AccessToken = "access-token"
	require.NoError(t, cm.SaveConfiguration())

	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Zero(t, info.Mode().Perm()&0o077, "a config holding an access token must not be readable by group or others")
}
