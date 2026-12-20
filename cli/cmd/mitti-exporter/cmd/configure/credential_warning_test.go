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
	require.NoError(t, printCredentialWarning(&out, configPath, configPath))

	assert.Contains(t, out.String(), "Config file location: "+configPath)
	assert.NotContains(t, out.String(), "symbolic link")
	assert.Contains(t, out.String(), "Do not commit it to version control")
	assert.Contains(t, out.String(), "WARNING: this file is inside the git repository at "+repo)
	assert.Contains(t, out.String(), "Add this line to "+filepath.Join(repo, ".gitignore")+" to exclude it:\n  /cli/mitti-exporter.yaml\n")
	assert.Contains(t, out.String(), "If git already tracks this file, run: git -C '"+repo+"' rm --cached -- 'cli/mitti-exporter.yaml'\n")
}

func TestPrintCredentialWarning_should_not_escalate_when_config_is_outside_git_repo(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "mitti-exporter.yaml")

	var out bytes.Buffer
	require.NoError(t, printCredentialWarning(&out, configPath, configPath))

	assert.Contains(t, out.String(), "Do not commit it to version control")
	assert.NotContains(t, out.String(), "WARNING")
	assert.NotContains(t, out.String(), ".gitignore")
}

func TestPrintCredentialWarning_should_guide_git_for_the_file_a_symbolic_link_saves_to(t *testing.T) {
	outside := t.TempDir()
	repo := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(repo, ".git"), 0o755))
	savePath := filepath.Join(repo, "secrets.yaml")
	configPath := filepath.Join(outside, "mitti-exporter.yaml")

	var out bytes.Buffer
	require.NoError(t, printCredentialWarning(&out, configPath, savePath))

	assert.Contains(t, out.String(), "Config file location: "+configPath)
	assert.Contains(t, out.String(), "the token is saved to: "+savePath)
	assert.Contains(t, out.String(), "/secrets.yaml")
	assert.NotContains(t, out.String(), "  /mitti-exporter.yaml")
}

func TestPrintCredentialWarning_should_return_write_error(t *testing.T) {
	repo := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(repo, ".git"), 0o755))

	err := printCredentialWarning(failingWriter{}, filepath.Join(repo, "mitti-exporter.yaml"), filepath.Join(repo, "mitti-exporter.yaml"))
	assert.ErrorIs(t, err, errWrite)
}

func TestGitignoreEntry_should_anchor_and_escape_glob_characters(t *testing.T) {
	assert.Equal(t, "/mitti-exporter.yaml", gitignoreEntry("mitti-exporter.yaml"))
	assert.Equal(t, "/cli/sub/mitti-exporter.yaml", gitignoreEntry(filepath.Join("cli", "sub", "mitti-exporter.yaml")))
	assert.Equal(t, `/configs/\[prod\]/mitti-exporter.yaml`, gitignoreEntry("configs/[prod]/mitti-exporter.yaml"))
	assert.Equal(t, `/a\*b\?c.yaml`, gitignoreEntry("a*b?c.yaml"))
	if runtime.GOOS != "windows" {
		// on Windows a backslash is a path separator, so only POSIX file names can contain one
		assert.Equal(t, `/a\*b\?c\\d.yaml`, gitignoreEntry(`a*b?c\d.yaml`))
	}
}

func TestShellQuote_should_quote_single_quotes(t *testing.T) {
	assert.Equal(t, `'my repo'`, shellQuote("my repo"))
	assert.Equal(t, `'it'\''s'`, shellQuote("it's"))
}

func TestResolveConfigPath_should_return_plain_path_unchanged(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mitti-exporter.yaml")

	resolved, err := resolveConfigPath(path)
	require.NoError(t, err)
	assert.Equal(t, path, resolved)
}

func TestResolveConfigPath_should_follow_symbolic_links_including_dangling_ones(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating symlinks needs extra privileges on Windows")
	}

	dir := t.TempDir()
	target := filepath.Join(dir, "secrets.yaml")
	link := filepath.Join(dir, "mitti-exporter.yaml")
	require.NoError(t, os.Symlink(target, link))

	resolved, err := resolveConfigPath(link)
	require.NoError(t, err)
	assert.Equal(t, target, resolved)
}

func TestResolveConfigPath_should_follow_relative_link_chains(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating symlinks needs extra privileges on Windows")
	}

	dir := t.TempDir()
	target := filepath.Join(dir, "real.yaml")
	require.NoError(t, os.WriteFile(target, nil, 0o600))
	middle := filepath.Join(dir, "middle.yaml")
	require.NoError(t, os.Symlink("real.yaml", middle))
	link := filepath.Join(dir, "mitti-exporter.yaml")
	require.NoError(t, os.Symlink("middle.yaml", link))

	resolved, err := resolveConfigPath(link)
	require.NoError(t, err)
	assert.Equal(t, target, resolved)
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
