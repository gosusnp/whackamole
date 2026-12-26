// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var (
	cfgFile   string
	configErr error
)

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

	home, err := os.UserHomeDir()
	defaultDBPath := "whackamole.db"
	if err == nil {
		defaultDBPath = filepath.Join(home, ".local", "share", "whackamole", "whackamole.db")
	}

	rootCmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file (default is ~/.whackamole.yaml and then ./.whackamole.yaml)")
	rootCmd.PersistentFlags().String("database", defaultDBPath, "path to the sqlite database")
	rootCmd.PersistentFlags().StringP("project", "p", "", "default project key")
}

// initConfig reads the config files. Only project is taken from them: a folder's
// file comes with its repository, which must not choose the database.
func initConfig() {
	_ = viper.BindPFlag("project", rootCmd.PersistentFlags().Lookup("project"))

	var paths []string
	if cfgFile != "" {
		paths = []string{cfgFile}
	} else {
		if home, err := os.UserHomeDir(); err == nil {
			paths = append(paths, filepath.Join(home, ".whackamole.yaml"))
		}
		// Read last, so that it wins.
		paths = append(paths, ".whackamole.yaml")
	}

	project := ""
	var setDatabase []string
	for _, path := range paths {
		file := viper.New()
		file.SetConfigFile(path)
		if err := file.ReadInConfig(); err != nil {
			continue
		}
		if file.IsSet("project") {
			project = file.GetString("project")
		}
		if file.IsSet("database") {
			if abs, err := filepath.Abs(path); err == nil {
				path = abs
			}
			if !slices.Contains(setDatabase, path) {
				setDatabase = append(setDatabase, path)
			}
		}
	}
	// Merged even when empty, to replace what an earlier run read.
	_ = viper.MergeConfigMap(map[string]any{"project": project})
	configErr = databaseKeyError(setDatabase)
}

// databaseKeyError reports the config files that set database. It leaves out the
// value, which may come from a cloned repository.
func databaseKeyError(files []string) error {
	if len(files) == 0 {
		return nil
	}
	verb := "sets"
	if len(files) > 1 {
		verb = "set"
	}
	return fmt.Errorf("%s %s database, which config files can no longer do. If you still need that database, "+
		"note its path and pass it as --database <path>. Then remove the line", strings.Join(files, " and "), verb)
}

// checkConfig fails every command while a config file sets database, rather than
// let it use another database than the user expects.
func checkConfig(cmd *cobra.Command, _ []string) error {
	// These must work anywhere: a shell may run completion as it starts.
	switch {
	case cmd == versionCmd, cmd.Name() == "help",
		cmd.Name() == cobra.ShellCompRequestCmd, cmd.Name() == cobra.ShellCompNoDescRequestCmd,
		cmd.HasParent() && cmd.Parent().Name() == "completion":
		return nil
	}
	if configErr != nil {
		// The usage text would bury the error.
		cmd.SilenceUsage = true
	}
	return configErr
}

func getDBPath(cmd *cobra.Command) string {
	path, _ := cmd.Flags().GetString("database")
	return path
}

func getProjectKey(cmd *cobra.Command) string {
	if cmd.Flags().Changed("project") {
		val, _ := cmd.Flags().GetString("project")
		return val
	}
	return viper.GetString("project")
}
