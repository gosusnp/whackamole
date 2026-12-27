// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"fmt"

	"github.com/gosusnp/whackamole/internal/db"
	"github.com/gosusnp/whackamole/internal/types"
	"github.com/spf13/cobra"
)

var configCmd = &cobra.Command{
	Use:   "config",
	Short: "Manage configuration",
	Long:  `Manage whack configuration, both local CLI settings and global database settings.`,
	// Without these, cobra prints the help for an unknown subcommand and reports
	// success.
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return cmd.Help()
	},
}

var configShowCmd = &cobra.Command{
	Use:   "show",
	Short: "Print the CLI configuration",
	Long:  `Print the database path, the project whack uses in this directory and where each comes from.`,
	Run: func(cmd *cobra.Command, args []string) {
		path, source := getDB(cmd)
		fmt.Fprintf(cmd.OutOrStdout(), "database: %s\n", path)
		fmt.Fprintf(cmd.OutOrStdout(), "database source: %s\n", source)
		choice, err := configuredProject(cmd)
		if err != nil {
			// Reported, not returned: this command is for finding out what is wrong.
			choice.source = err.Error()
		}
		fmt.Fprintf(cmd.OutOrStdout(), "project: %s\n", printableLine(choice.key))
		fmt.Fprintf(cmd.OutOrStdout(), "project source: %s\n", printableLine(choice.source))
	},
}

// configuredProject resolves the project, opening the database only if needed.
func configuredProject(cmd *cobra.Command) (projectChoice, error) {
	if cmd.Flags().Changed("project") {
		return resolveProject(cmd, nil)
	}
	database, err := db.Open(getDBPath(cmd))
	if err != nil {
		return projectChoice{}, err
	}
	defer database.Close()
	return resolveProject(cmd, database)
}

var configSetCmd = &cobra.Command{
	Use:   "set <key> <value>",
	Short: "Set a global database configuration value",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		key := args[0]
		value := args[1]

		database, err := db.Open(getDBPath(cmd))
		if err != nil {
			return err
		}

		store := db.NewConfigStore(database)
		err = store.UpdateConfig(types.GlobalConfigKey(key), value)
		if err != nil {
			return err
		}

		fmt.Fprintf(cmd.OutOrStdout(), "Config '%s' set successfully.\n", key)
		return nil
	},
}

var configListCmd = &cobra.Command{
	Use:   "list",
	Short: "List all global database configurations",
	RunE: func(cmd *cobra.Command, args []string) error {
		database, err := db.Open(getDBPath(cmd))
		if err != nil {
			return err
		}

		store := db.NewConfigStore(database)
		configs, err := store.GetConfigs()
		if err != nil {
			return err
		}

		if len(configs) == 0 {
			fmt.Fprintln(cmd.OutOrStdout(), "No configurations found.")
			return nil
		}

		for _, c := range configs {
			fmt.Fprintf(cmd.OutOrStdout(), "%s: %s\n", printableLine(string(c.Key)), indented(c.Value))
		}
		return nil
	},
}

func init() {
	configCmd.AddCommand(configShowCmd)
	configCmd.AddCommand(configSetCmd)
	configCmd.AddCommand(configListCmd)
	rootCmd.AddCommand(configCmd)
}
