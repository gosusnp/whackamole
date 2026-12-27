// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"fmt"
	"os"
	"strings"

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
	Long:  `Print the database path, the project whack uses in this directory and where that comes from.`,
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Fprintf(cmd.OutOrStdout(), "database: %s\n", getDBPath(cmd))
		choice, err := configuredProject(cmd)
		if err != nil {
			// Reported, not returned: this command is for finding out what is wrong.
			choice.source = err.Error()
		}
		fmt.Fprintf(cmd.OutOrStdout(), "project: %s\n", choice.key)
		fmt.Fprintf(cmd.OutOrStdout(), "project source: %s\n", choice.source)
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
			fmt.Fprintf(cmd.OutOrStdout(), "%s: %s\n", c.Key, c.Value)
		}
		return nil
	},
}

var configWriteLocalMDsCmd = &cobra.Command{
	Use:   "write-local-mds",
	Short: "Write or update CLAUDE.local.md and GEMINI.local.md with configured template",
	Long:  `Write or update CLAUDE.local.md and GEMINI.local.md in the current directory using the global local_md_template.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		database, err := db.Open(getDBPath(cmd))
		if err != nil {
			return err
		}
		defer database.Close()

		projectKey, err := getProjectKey(cmd, database)
		if err != nil {
			return err
		}

		store := db.NewConfigStore(database)
		config, err := store.GetConfig(types.ConfigKeyLocalMDTemplate)
		if err != nil {
			return err
		}

		if config == nil || config.Value == "" {
			return fmt.Errorf("local_md_template is not configured")
		}

		template := config.Value
		content := strings.ReplaceAll(template, "$PROJECT_KEY", string(projectKey))

		files := []string{"CLAUDE.local.md", "GEMINI.local.md"}
		for _, filename := range files {
			if err := updateLocalMD(filename, content); err != nil {
				return fmt.Errorf("failed to update %s: %w", filename, err)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Updated %s\n", filename)
		}

		return nil
	},
}

func updateLocalMD(filename, content string) error {
	const startMarker = "<!-- whackAmole-start -->"
	const endMarker = "<!-- whackAmole-end -->"

	var existingContent string
	data, err := os.ReadFile(filename)
	if err == nil {
		existingContent = string(data)
	} else if !os.IsNotExist(err) {
		return err
	}

	newSection := fmt.Sprintf("%s\n%s\n%s", startMarker, strings.TrimSpace(content), endMarker)

	if existingContent == "" {
		return os.WriteFile(filename, []byte(newSection+"\n"), 0644)
	}

	startIdx := strings.Index(existingContent, startMarker)
	endIdx := strings.Index(existingContent, endMarker)

	if startIdx != -1 && endIdx != -1 && endIdx > startIdx {
		updatedContent := existingContent[:startIdx] + newSection + existingContent[endIdx+len(endMarker):]
		return os.WriteFile(filename, []byte(updatedContent), 0644)
	}

	// Handle corrupted markers: if only one is present, replace from that point
	if startIdx != -1 {
		updatedContent := existingContent[:startIdx] + newSection
		return os.WriteFile(filename, []byte(updatedContent+"\n"), 0644)
	}
	if endIdx != -1 {
		updatedContent := newSection + existingContent[endIdx+len(endMarker):]
		return os.WriteFile(filename, []byte(updatedContent), 0644)
	}

	if !strings.HasSuffix(existingContent, "\n") {
		existingContent += "\n"
	}
	return os.WriteFile(filename, []byte(existingContent+"\n"+newSection+"\n"), 0644)
}

func init() {
	configCmd.AddCommand(configShowCmd)
	configCmd.AddCommand(configSetCmd)
	configCmd.AddCommand(configListCmd)
	configCmd.AddCommand(configWriteLocalMDsCmd)
	rootCmd.AddCommand(configCmd)
}
