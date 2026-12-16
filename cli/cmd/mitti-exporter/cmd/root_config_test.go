package cmd

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func useTempConfigHome(t *testing.T) string {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("APPDATA", filepath.Join(home, "AppData"))
	base, err := os.UserConfigDir()
	require.NoError(t, err)
	return filepath.Join(base, "mitti-exporter")
}

func TestResolveConfigFileDefault(t *testing.T) {
	t.Run("uses the user config directory", func(t *testing.T) {
		dir := useTempConfigHome(t)
		t.Chdir(t.TempDir())

		assert.Equal(t, filepath.Join(dir, "mitti-exporter.yaml"), resolveConfigFile(""))
	})

	t.Run("migrates a working directory file", func(t *testing.T) {
		dir := useTempConfigHome(t)
		wd := t.TempDir()
		t.Chdir(wd)
		require.NoError(t, os.WriteFile("mitti-exporter.yaml", []byte("access_token: secret\n"), 0644))

		got := resolveConfigFile("")

		assert.Equal(t, filepath.Join(dir, "mitti-exporter.yaml"), got)
		assert.FileExists(t, got)
		assert.NoFileExists(t, filepath.Join(wd, "mitti-exporter.yaml"))
	})

	t.Run("keeps using a pre-rebrand file in the config directory", func(t *testing.T) {
		dir := useTempConfigHome(t)
		t.Chdir(t.TempDir())
		require.NoError(t, os.MkdirAll(dir, 0700))
		legacy := filepath.Join(dir, "safetyculture-exporter.yaml")
		require.NoError(t, os.WriteFile(legacy, []byte("access_token: secret\n"), 0600))

		assert.Equal(t, legacy, resolveConfigFile(""))
	})

	t.Run("an explicit path is used as given and never migrated", func(t *testing.T) {
		useTempConfigHome(t)
		wd := t.TempDir()
		t.Chdir(wd)
		require.NoError(t, os.WriteFile("mitti-exporter.yaml", []byte("access_token: secret\n"), 0644))

		assert.Equal(t, "./mitti-exporter.yaml", resolveConfigFile("./mitti-exporter.yaml"))
		assert.FileExists(t, filepath.Join(wd, "mitti-exporter.yaml"))
	})
}
