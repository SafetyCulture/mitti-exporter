package configure

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPrintCredentialWarning_should_escalate_when_config_is_inside_git_repo(t *testing.T) {
	repo := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(repo, ".git"), 0o755))
	configPath := filepath.Join(repo, "cli", "mitti-exporter.yaml")

	var out bytes.Buffer
	require.NoError(t, printCredentialWarning(&out, configPath))

	assert.Contains(t, out.String(), "Config file location: "+configPath)
	assert.Contains(t, out.String(), "Do not commit it to version control")
	assert.Contains(t, out.String(), "WARNING: this file is inside the git repository at "+repo)
	assert.Contains(t, out.String(), "Add this line to "+filepath.Join(repo, ".gitignore")+" to exclude it:\n  /cli/mitti-exporter.yaml\n")
	assert.Contains(t, out.String(), "git rm --cached cli/mitti-exporter.yaml")
}

func TestPrintCredentialWarning_should_not_escalate_when_config_is_outside_git_repo(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "mitti-exporter.yaml")

	var out bytes.Buffer
	require.NoError(t, printCredentialWarning(&out, configPath))

	assert.Contains(t, out.String(), "Do not commit it to version control")
	assert.NotContains(t, out.String(), "WARNING")
	assert.NotContains(t, out.String(), ".gitignore")
}

func TestPrintCredentialWarning_should_return_write_error(t *testing.T) {
	repo := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(repo, ".git"), 0o755))

	err := printCredentialWarning(failingWriter{}, filepath.Join(repo, "mitti-exporter.yaml"))
	assert.ErrorIs(t, err, errWrite)
}

func TestGitignoreEntry_should_anchor_and_escape_glob_characters(t *testing.T) {
	assert.Equal(t, "/mitti-exporter.yaml", gitignoreEntry("mitti-exporter.yaml"))
	assert.Equal(t, "/cli/sub/mitti-exporter.yaml", gitignoreEntry(filepath.Join("cli", "sub", "mitti-exporter.yaml")))
	assert.Equal(t, `/configs/\[prod\]/mitti-exporter.yaml`, gitignoreEntry("configs/[prod]/mitti-exporter.yaml"))
	assert.Equal(t, `/a\*b\?c\\d.yaml`, gitignoreEntry(`a*b?c\d.yaml`))
}

func TestFindGitRoot_should_find_nearest_git_entry(t *testing.T) {
	outer := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(outer, ".git"), 0o755))
	inner := filepath.Join(outer, "sub", "repo")
	require.NoError(t, os.MkdirAll(inner, 0o755))
	// linked worktrees use a .git file rather than a directory
	require.NoError(t, os.WriteFile(filepath.Join(inner, ".git"), []byte("gitdir: ../../.git/worktrees/x"), 0o600))

	root, found, err := findGitRoot(filepath.Join(inner, "deep"))
	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, inner, root)
}

func TestFindGitRoot_should_report_not_found_outside_git_repo(t *testing.T) {
	_, found, err := findGitRoot(t.TempDir())
	require.NoError(t, err)
	assert.False(t, found)
}

func TestFindGitRoot_should_return_stat_errors_other_than_missing_entry(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the error for a path under a regular file differs on Windows")
	}

	// a regular file in the middle of the path makes stat fail with ENOTDIR, which is not "does not exist"
	file := filepath.Join(t.TempDir(), "not-a-directory")
	require.NoError(t, os.WriteFile(file, nil, 0o600))

	_, _, err := findGitRoot(filepath.Join(file, "config"))
	assert.Error(t, err)
	assert.False(t, errors.Is(err, os.ErrNotExist))
}

var errWrite = errors.New("write failed")

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) {
	return 0, errWrite
}
