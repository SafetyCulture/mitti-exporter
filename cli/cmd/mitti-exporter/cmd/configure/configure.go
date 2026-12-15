package configure

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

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
	printCredentialWarning(os.Stdout, configPath)
	return nil
}

// printCredentialWarning reports where the config file was written and that it holds a live API token.
// When the file sits inside a git working tree it escalates the notice and names the .gitignore entry
// that keeps the token out of commits.
func printCredentialWarning(w io.Writer, configPath string) {
	fmt.Fprintf(w, "Config file location: %s\n", configPath)
	fmt.Fprintln(w, "It contains your SafetyCulture API access token. Do not commit it to version control.")

	repoRoot, found := findGitRoot(filepath.Dir(configPath))
	if !found {
		return
	}

	relPath, err := filepath.Rel(repoRoot, configPath)
	if err != nil {
		relPath = configPath
	}
	fmt.Fprintf(w, "\nWARNING: this file is inside the git repository at %s and would be staged by 'git add -A'.\n", repoRoot)
	fmt.Fprintf(w, "Add this line to %s to exclude it:\n  %s\n", filepath.Join(repoRoot, ".gitignore"), filepath.ToSlash(relPath))
}

// findGitRoot walks up from dir and returns the nearest directory containing a .git entry.
// .git is a file in linked worktrees and a directory otherwise, so either one counts.
func findGitRoot(dir string) (string, bool) {
	for {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return dir, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}
