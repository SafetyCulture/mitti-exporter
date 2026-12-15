package configure

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	util "github.com/SafetyCulture/mitti-exporter/cmd/mitti-exporter/cmd/utils"
	exporterAPI "github.com/SafetyCulture/mitti-exporter/pkg/api"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

// Cmd is used to initialize configuration file
func Cmd() *cobra.Command {
	return &cobra.Command{
		Use:   "configure",
		Short: "Initialises your configuration file.",
		Long:  `Initialises your config file with your access token and other configuration options.`,
		RunE:  generateYamlConfiguration,
	}
}

func generateYamlConfiguration(*cobra.Command, []string) error {
	cm := exporterAPI.NewConfigurationManager("", viper.ConfigFileUsed())
	err := cm.SaveConfiguration()
	util.Check(err, "while writing config to file")
	fmt.Println("Config file created successfully \U0001f389")

	configPath, err := filepath.Abs(viper.ConfigFileUsed())
	util.Check(err, "while resolving config file path")
	return printCredentialWarning(os.Stdout, configPath)
}

// printCredentialWarning reports where the config file was written and that it holds a live API token.
// When the file sits inside a git working tree it escalates the notice and names the .gitignore entry
// that keeps the token out of commits.
func printCredentialWarning(w io.Writer, configPath string) error {
	repoRoot, inRepo, err := findGitRoot(filepath.Dir(configPath))
	if err != nil {
		return fmt.Errorf("while checking for a git repository: %w", err)
	}

	var msg strings.Builder
	fmt.Fprintf(&msg, "Config file location: %s\n", configPath)
	fmt.Fprintln(&msg, "It contains your SafetyCulture API access token. Do not commit it to version control.")
	if inRepo {
		relPath, err := filepath.Rel(repoRoot, configPath)
		if err != nil {
			relPath = configPath
		}
		fmt.Fprintf(&msg, "\nWARNING: this file is inside the git repository at %s and would be staged by 'git add -A'.\n", repoRoot)
		fmt.Fprintf(&msg, "Add this line to %s to exclude it:\n  %s\n", filepath.Join(repoRoot, ".gitignore"), gitignoreEntry(relPath))
		fmt.Fprintf(&msg, "If git already tracks this file, run 'git rm --cached %s' and commit the removal.\n", filepath.ToSlash(relPath))
	}

	_, err = io.WriteString(w, msg.String())
	return err
}

// gitignoreEntry returns the repository-relative path as a .gitignore pattern that matches only that file.
// The leading slash anchors the pattern at the repository root, and glob metacharacters are escaped so
// that the pattern matches the literal file name.
func gitignoreEntry(relPath string) string {
	var b strings.Builder
	b.WriteByte('/')
	for _, r := range filepath.ToSlash(relPath) {
		if strings.ContainsRune(`\*?[]`, r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// findGitRoot walks up from dir and returns the nearest directory containing a .git entry.
// .git is a file in linked worktrees and a directory otherwise, so either one counts.
// Only a missing entry moves the search up; any other error is returned to the caller.
func findGitRoot(dir string) (string, bool, error) {
	for {
		_, err := os.Stat(filepath.Join(dir, ".git"))
		switch {
		case err == nil:
			return dir, true, nil
		case !errors.Is(err, fs.ErrNotExist):
			return "", false, err
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false, nil
		}
		dir = parent
	}
}
