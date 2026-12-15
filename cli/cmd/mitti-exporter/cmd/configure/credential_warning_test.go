package configure

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPrintCredentialWarning_should_escalate_when_config_is_inside_git_repo(t *testing.T) {
	repo := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(repo, ".git"), 0o755))
	configPath := filepath.Join(repo, "cli", "mitti-exporter.yaml")

	var out bytes.Buffer
	printCredentialWarning(&out, configPath)

	assert.Contains(t, out.String(), "Config file location: "+configPath)
	assert.Contains(t, out.String(), "Do not commit it to version control")
	assert.Contains(t, out.String(), "WARNING: this file is inside the git repository at "+repo)
	assert.Contains(t, out.String(), "Add this line to "+filepath.Join(repo, ".gitignore")+" to exclude it:\n  cli/mitti-exporter.yaml")
}

func TestPrintCredentialWarning_should_not_escalate_when_config_is_outside_git_repo(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "mitti-exporter.yaml")

	var out bytes.Buffer
	printCredentialWarning(&out, configPath)

	assert.Contains(t, out.String(), "Do not commit it to version control")
	assert.NotContains(t, out.String(), "WARNING")
	assert.NotContains(t, out.String(), ".gitignore")
}

func TestFindGitRoot_should_find_nearest_git_entry(t *testing.T) {
	outer := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(outer, ".git"), 0o755))
	inner := filepath.Join(outer, "sub", "repo")
	require.NoError(t, os.MkdirAll(inner, 0o755))
	// linked worktrees use a .git file rather than a directory
	require.NoError(t, os.WriteFile(filepath.Join(inner, ".git"), []byte("gitdir: ../../.git/worktrees/x"), 0o600))

	root, found := findGitRoot(filepath.Join(inner, "deep"))
	assert.True(t, found)
	assert.Equal(t, inner, root)
}

func TestFindGitRoot_should_report_not_found_outside_git_repo(t *testing.T) {
	_, found := findGitRoot(t.TempDir())
	assert.False(t, found)
}
