package api

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMigrateLegacyConfig(t *testing.T) {
	t.Run("moves the working directory file into the config directory", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "config", ConfigDirName)
		wd := t.TempDir()
		src := filepath.Join(wd, ConfigFileName)
		require.NoError(t, os.WriteFile(src, []byte("access_token: secret\n"), 0644))

		from, err := MigrateLegacyConfig(dir, wd)

		require.NoError(t, err)
		assert.Equal(t, src, from)
		got, err := os.ReadFile(filepath.Join(dir, ConfigFileName))
		require.NoError(t, err)
		assert.Equal(t, "access_token: secret\n", string(got))
		assert.NoFileExists(t, src)
		if runtime.GOOS != "windows" {
			info, err := os.Stat(filepath.Join(dir, ConfigFileName))
			require.NoError(t, err)
			assert.Equal(t, os.FileMode(0600), info.Mode().Perm())
			dirInfo, err := os.Stat(dir)
			require.NoError(t, err)
			assert.Equal(t, os.FileMode(0700), dirInfo.Mode().Perm())
		}
	})

	t.Run("renames the pre-rebrand file", func(t *testing.T) {
		dir := t.TempDir()
		wd := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(wd, LegacyConfigFileName), []byte("access_token: old\n"), 0644))

		from, err := MigrateLegacyConfig(dir, wd)

		require.NoError(t, err)
		assert.Equal(t, filepath.Join(wd, LegacyConfigFileName), from)
		assert.FileExists(t, filepath.Join(dir, ConfigFileName))
		assert.NoFileExists(t, filepath.Join(wd, LegacyConfigFileName))
	})

	t.Run("leaves the working directory file when the config directory already has one", func(t *testing.T) {
		for _, existing := range []string{ConfigFileName, LegacyConfigFileName} {
			dir := t.TempDir()
			wd := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(dir, existing), []byte("access_token: current\n"), 0600))
			src := filepath.Join(wd, ConfigFileName)
			require.NoError(t, os.WriteFile(src, []byte("access_token: other\n"), 0644))

			from, err := MigrateLegacyConfig(dir, wd)

			require.NoError(t, err)
			assert.Empty(t, from)
			assert.FileExists(t, src)
		}
	})

	t.Run("does nothing when there is no working directory file", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), ConfigDirName)

		from, err := MigrateLegacyConfig(dir, t.TempDir())

		require.NoError(t, err)
		assert.Empty(t, from)
		assert.NoDirExists(t, dir)
	})
}

func TestSaveConfigurationCreatesMissingDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nested", ConfigDirName)

	require.NoError(t, NewConfigurationManager(dir, ConfigFileName).SaveConfiguration())

	assert.FileExists(t, filepath.Join(dir, ConfigFileName))
}
