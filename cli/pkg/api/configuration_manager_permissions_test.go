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

func TestConfigurationManager_SaveConfiguration_should_update_symlink_target(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating symlinks needs extra privileges on Windows")
	}

	dir := t.TempDir()
	target := filepath.Join(dir, "dotfiles-mitti-exporter.yaml")
	link := filepath.Join(dir, "mitti-exporter.yaml")
	require.NoError(t, os.WriteFile(target, []byte("access_token: old"), 0o600))
	require.NoError(t, os.Symlink(target, link))

	cm := api.NewConfigurationManager(dir, "mitti-exporter.yaml")
	cm.Configuration.AccessToken = "access-token"
	require.NoError(t, cm.SaveConfiguration())

	info, err := os.Lstat(link)
	require.NoError(t, err)
	assert.NotZero(t, info.Mode()&os.ModeSymlink, "the symlink must be kept")

	saved, err := api.NewConfigurationManagerFromFile("", target)
	require.NoError(t, err)
	assert.Equal(t, "access-token", saved.Configuration.AccessToken)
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

func TestConfigurationManager_SaveConfiguration_should_create_target_of_dangling_symlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating symlinks needs extra privileges on Windows")
	}

	dir := t.TempDir()
	target := filepath.Join(dir, "secrets.yaml")
	link := filepath.Join(dir, "mitti-exporter.yaml")
	require.NoError(t, os.Symlink(target, link))

	cm := api.NewConfigurationManager(dir, "mitti-exporter.yaml")
	cm.Configuration.AccessToken = "access-token"
	require.NoError(t, cm.SaveConfiguration())

	info, err := os.Lstat(link)
	require.NoError(t, err)
	assert.NotZero(t, info.Mode()&os.ModeSymlink, "the symlink must be kept")

	saved, err := api.NewConfigurationManagerFromFile("", target)
	require.NoError(t, err)
	assert.Equal(t, "access-token", saved.Configuration.AccessToken)
}

func TestConfigurationManager_SaveConfiguration_should_leave_read_only_file_unchanged(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX file modes are not enforced on Windows")
	}
	if os.Geteuid() == 0 {
		t.Skip("root can write read-only files")
	}

	dir := t.TempDir()
	path := filepath.Join(dir, "mitti-exporter.yaml")
	require.NoError(t, os.WriteFile(path, []byte("access_token: old"), 0o400))
	require.NoError(t, os.Chmod(path, 0o400))

	cm := api.NewConfigurationManager(dir, "mitti-exporter.yaml")
	cm.Configuration.AccessToken = "access-token"
	assert.Error(t, cm.SaveConfiguration())

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "access_token: old", string(data))
}
