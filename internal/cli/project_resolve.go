// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/gosusnp/whackamole/internal/db"
	"github.com/gosusnp/whackamole/internal/types"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

// projectChoice is the project a command works on, and where that came from.
type projectChoice struct {
	key    string
	source string
}

const noProjectSource = "none"

// resolveProject picks the project: --project, else the one listing the current
// directory, else the default of the home or --config file. database may be nil
// if --project is given. A failed lookup never falls back to the default, as
// some commands delete.
func resolveProject(cmd *cobra.Command, database *sql.DB) (projectChoice, error) {
	if cmd.Flags().Changed("project") {
		key, _ := cmd.Flags().GetString("project")
		return projectChoice{key: key, source: "--project"}, nil
	}
	cwd, err := os.Getwd()
	if err != nil {
		return projectChoice{}, fmt.Errorf("failed to find the current directory: %w", err)
	}
	keys, dir, err := db.NewDirectoryStore(database).ProjectsFor(cwd)
	if err != nil {
		return projectChoice{}, err
	}
	switch {
	case len(keys) > 1:
		return projectChoice{}, fmt.Errorf("several projects list %q (%s): pass -p <key>", dir, joinKeys(keys, ", "))
	case len(keys) == 1:
		return projectChoice{key: string(keys[0]), source: dir + " (allowed directory)"}, nil
	}

	key := viper.GetString("project")
	if key == "" {
		return projectChoice{source: noProjectSource}, nil
	}
	if cfgFile != "" {
		return projectChoice{key: key, source: cfgFile}, nil
	}
	return projectChoice{key: key, source: "~/" + localConfigFile}, nil
}

// getProjectKey returns the key of the project a command works on.
func getProjectKey(cmd *cobra.Command, database *sql.DB) (types.ProjectKey, error) {
	choice, err := resolveProject(cmd, database)
	if err != nil {
		return "", err
	}
	if choice.key == "" {
		return "", errors.New("no project for this directory: pass -p <key>, set project in ~/" + localConfigFile +
			", or run `whack project dir add <key>`, which also applies that project's commands and checker mode here")
	}
	return types.ProjectKey(choice.key), nil
}

func joinKeys(keys []types.ProjectKey, sep string) string {
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = string(k)
	}
	return strings.Join(parts, sep)
}
