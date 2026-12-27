// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gosusnp/whackamole/internal/db"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var (
	cfgFile string
	// configErr is why no command may run: a folder's config file, or one that
	// cannot be read.
	configErr error
	// The config file's database, and why it cannot be used.
	configDatabase       string
	configDatabaseSource string
	configDatabaseErr    error
	// Empty without a home directory: a relative path could open a database that
	// came with the current folder.
	defaultDBPath string
)

const configFileName = ".whackamole.yaml"

var rootCmd = &cobra.Command{
	Use:   "whack",
	Short: "Squash bugs and hammer down tasks with agent-grade precision.",
	Long: `In the fast-paced world of agent-assisted coding, tasks can pop up like moles.
whack gives you the tools to track, manage, and complete these tasks with speed and reliability.`,
	PersistentPreRunE: checkConfig,
}

// Execute runs the CLI.
func Execute() {
	err := rootCmd.Execute()
	if err != nil {
		os.Exit(1)
	}
}

func init() {
	cobra.OnInitialize(initConfig)

	defaultDBPath = databaseUnder(homeDir())

	rootCmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file to use instead of ~/.whackamole.yaml")
	// No default on the flag: the help would show it as what is used.
	rootCmd.PersistentFlags().String("database", "", "path to the sqlite database (default: database in the config "+
		"file, else ~/.local/share/whackamole/whackamole.db)")
	rootCmd.PersistentFlags().StringP("project", "p", "", "project key (default: the current directory's project, else the config file's)")
}

// homeDir returns "" if the home directory is unknown. A relative one counts as
// unknown: it is inside the current folder, which may be a cloned repository.
func homeDir() string {
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return ""
	}
	return home
}

// databaseUnder returns the default database in home, or "" without one.
func databaseUnder(home string) string {
	if home == "" {
		return ""
	}
	return filepath.Join(home, ".local", "share", "whackamole", "whackamole.db")
}

// initConfig reads the --config file, else the home one. A folder's file comes
// with its repository, so it is read only if --config names it.
func initConfig() {
	_ = viper.BindPFlag("project", rootCmd.PersistentFlags().Lookup("project"))

	configErr, configDatabaseErr = nil, nil
	configDatabase, configDatabaseSource = "", ""

	home := homeDir()

	project := ""
	// Merged even when empty, to replace what an earlier run read.
	defer func() { _ = viper.MergeConfigMap(map[string]any{"project": project}) }()

	homeFile := ""
	if home != "" {
		homeFile = filepath.Join(home, configFileName)
	}
	if configErr = folderFileError(homeFile, cfgFile); configErr != nil {
		return
	}

	path, source := cfgFile, cfgFile
	if cfgFile == "" {
		if homeFile == "" {
			return
		}
		// Lstat, so that a link to a missing file is not taken for no file.
		if _, err := os.Lstat(homeFile); errors.Is(err, fs.ErrNotExist) {
			return
		}
		path, source = homeFile, "~/"+configFileName
	}

	file := viper.New()
	file.SetConfigFile(path)
	if err := file.ReadInConfig(); err != nil {
		fix := ""
		if cfgFile == "" {
			fix = ". Fix or remove it"
		}
		configErr = fmt.Errorf("cannot read config file %s: %w%s", path, err, fix)
		return
	}
	project = file.GetString("project")

	// A null value shows only in AllKeys, and an empty map only in Get.
	value := file.Get("database")
	if value == nil && !slices.Contains(file.AllKeys(), "database") {
		return
	}
	configDatabaseSource = source
	configDatabase, configDatabaseErr = databasePath(value, home)
	if configDatabaseErr != nil {
		configDatabaseErr = fmt.Errorf("%s: %w", path, configDatabaseErr)
	}
}

// folderFileError refuses a config file in the current folder, unless it is one
// of allowed: the home file or the --config one. It is not read to decide.
func folderFileError(allowed ...string) error {
	_, err := os.Lstat(configFileName)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	// Stat both, to follow links.
	if info, err := os.Stat(configFileName); err == nil {
		for _, path := range allowed {
			if other, err := os.Stat(path); err == nil && os.SameFile(info, other) {
				return nil
			}
		}
	}
	path, err := filepath.Abs(configFileName)
	if err != nil {
		path = configFileName
	}
	return fmt.Errorf("%s is no longer read, and whack will not run here while it exists. If it sets database, "+
		"note the path, then pass --database or set it in ~/.whackamole.yaml as an absolute or ~/ path. Delete the file. If it set project, "+
		"then run `whack project dir add <key>` here, which also applies that project's commands and checker mode", path)
}

// databasePath checks a config file's database. A relative path would depend on
// the folder whack runs in.
func databasePath(value any, home string) (string, error) {
	path, _ := value.(string)
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		if home == "" {
			return "", errors.New("database starts with ~/, but the home directory is unknown")
		}
		return filepath.Join(home, rest), nil
	}
	if !filepath.IsAbs(path) {
		const want = "it must be an absolute path or start with ~/"
		if text, ok := value.(string); ok {
			return "", fmt.Errorf("database is %q, but %s", text, want)
		}
		// Printed, another value would show as Go syntax.
		return "", errors.New("database has no usable value: " + want + ". Set one or remove the line")
	}
	return path, nil
}

// checkConfig fails commands when the config cannot be used, rather than let them
// use another database or project than the user expects.
func checkConfig(cmd *cobra.Command, _ []string) error {
	// These must work anywhere: a shell may run completion as it starts.
	switch {
	case cmd == versionCmd, cmd.Name() == "help",
		cmd.Name() == cobra.ShellCompRequestCmd, cmd.Name() == cobra.ShellCompNoDescRequestCmd,
		cmd.HasParent() && cmd.Parent().Name() == "completion":
		return nil
	}
	err := configErr
	// --database wins, so the file's cannot matter.
	if err == nil && !cmd.Flags().Changed("database") {
		err = configDatabaseErr
	}
	if err == nil && getDBPath(cmd) == "" && !cmd.Flags().Changed("database") {
		err = errors.New("the home directory is unknown, so there is no default database: " +
			"set HOME (USERPROFILE on Windows) to an absolute path, or pass --database")
	}
	if err != nil {
		// The usage text would bury the error.
		cmd.SilenceUsage = true
		return err
	}
	// Older versions created it readable by others. Only the default one: the
	// folder of another may be shared on purpose.
	if path := getDBPath(cmd); defaultDBPath != "" && filepath.Clean(path) == defaultDBPath {
		db.Restrict(path)
	}
	return nil
}

func getDBPath(cmd *cobra.Command) string {
	path, _ := getDB(cmd)
	return path
}

// getDB returns the database path and where it comes from.
func getDB(cmd *cobra.Command) (path, source string) {
	flag, _ := cmd.Flags().GetString("database")
	switch {
	case cmd.Flags().Changed("database"):
		return flag, "--database"
	case configDatabase != "":
		return configDatabase, configDatabaseSource
	}
	return defaultDBPath, "default"
}
