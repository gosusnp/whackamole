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
	// projectErr reports a folder's config file that still names a project.
	projectErr error
)

const localConfigFile = ".whackamole.yaml"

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

	rootCmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file (default is ~/.whackamole.yaml)")
	rootCmd.PersistentFlags().String("database", defaultDBPath, "path to the sqlite database")
	rootCmd.PersistentFlags().StringP("project", "p", "", "project key (default: the current directory's project, else the config file's)")
}

// initConfig reads the config files. Only project is taken from them, and never
// from the folder's file: it comes with its repository. That file is still read
// to refuse a database or a project it sets.
func initConfig() {
	_ = viper.BindPFlag("project", rootCmd.PersistentFlags().Lookup("project"))

	var paths []string
	var homeInfo os.FileInfo
	if cfgFile != "" {
		paths = []string{cfgFile}
	} else {
		if home, err := os.UserHomeDir(); err == nil {
			path := filepath.Join(home, localConfigFile)
			paths = append(paths, path)
			homeInfo, _ = os.Stat(path)
		}
		paths = append(paths, localConfigFile)
	}

	project := ""
	projectErr = nil
	var setDatabase []string
	for _, path := range paths {
		file := viper.New()
		file.SetConfigFile(path)
		if err := file.ReadInConfig(); err != nil {
			continue
		}
		// In the home directory, the folder's file is the home one.
		folderFile := cfgFile == "" && path == localConfigFile
		if folderFile {
			info, err := os.Stat(path)
			folderFile = err != nil || homeInfo == nil || !os.SameFile(info, homeInfo)
		}
		if file.IsSet("project") {
			if folderFile {
				abs := path
				if a, err := filepath.Abs(path); err == nil {
					abs = a
				}
				// The value is left out: it may come from a cloned repository.
				projectErr = fmt.Errorf("%s sets project, which it can no longer do. Remove that line, then run "+
					"`whack project dir add <key>`, which also applies that project's commands and checker mode there", abs)
			} else {
				project = file.GetString("project")
			}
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

// checkConfig fails commands while a config file sets what it cannot, rather than
// let them use another database or project than the user expects.
func checkConfig(cmd *cobra.Command, _ []string) error {
	// These must work anywhere: a shell may run completion as it starts.
	switch {
	case cmd == versionCmd, cmd.Name() == "help",
		cmd.Name() == cobra.ShellCompRequestCmd, cmd.Name() == cobra.ShellCompNoDescRequestCmd,
		cmd.HasParent() && cmd.Parent().Name() == "completion":
		return nil
	}
	err := configErr
	// The MCP server never takes a project from that file, and agents would lose
	// every tool.
	if err == nil && cmd != mcpCmd && cmd != mcpServeCmd {
		err = projectErr
	}
	if err != nil {
		// The usage text would bury the error.
		cmd.SilenceUsage = true
	}
	return err
}

func getDBPath(cmd *cobra.Command) string {
	path, _ := cmd.Flags().GetString("database")
	return path
}
