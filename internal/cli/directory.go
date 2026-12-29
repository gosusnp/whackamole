// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"database/sql"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/gosusnp/whackamole/internal/db"
	"github.com/gosusnp/whackamole/internal/types"
	"github.com/spf13/cobra"
)

var projectDirCmd = &cobra.Command{
	Use:   "dir",
	Short: "Choose the directories that use a project",
	Long: `Choose the directories of a project.

In one of them, or in a directory inside it, agents and whack commands use this
project unless told otherwise. Where several projects list directories, the
nearest one wins. If several list the same one, whack commands there need -p and
agents are told to ask.

The project's commands, auto checker mode, Docker socket and sandbox settings apply there too.
Elsewhere a crew starts without them, whichever project its task is in. A git worktree outside
a listed directory is not covered: add it too.

A change applies to checkers started or woken afterwards.`,
}

var projectDirAddCmd = &cobra.Command{
	Use:     "add <key> [dir]",
	Short:   "Allow a directory (default: the current one)",
	Example: "  whack project dir add myapp\n  whack project dir add myapp ~/work/myapp",
	Args:    cobra.RangeArgs(1, 2),
	RunE: func(cmd *cobra.Command, args []string) error {
		dir, err := argDirectory(args)
		if err != nil {
			return err
		}
		return withProject(cmd, args[0], func(database *sql.DB, p *types.Project) error {
			added, err := db.NewDirectoryStore(database).Add(p.ID, dir)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Added to %s: %s\n", p.Key, printableLine(string(added)))
			printAddedUse(cmd.OutOrStdout(), database, p.Key, added)
			fmt.Fprintln(cmd.OutOrStdout(), "Checkers started or woken from now on in it, or in a directory inside it, "+
				"get the project's commands, checker mode, Docker socket and sandbox settings.")
			return nil
		})
	},
}

var projectDirListCmd = &cobra.Command{
	Use:   "list <key>",
	Short: "List the allowed directories",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return withProject(cmd, args[0], func(database *sql.DB, p *types.Project) error {
			paths, err := db.NewDirectoryStore(database).List(p.ID)
			if err != nil {
				return err
			}
			if len(paths) == 0 {
				fmt.Fprintf(cmd.OutOrStdout(), "No directories for %s: no directory uses it by default, and its commands, auto mode, Docker socket and sandbox settings apply nowhere.\n", p.Key)
				return nil
			}
			for _, path := range paths {
				fmt.Fprintln(cmd.OutOrStdout(), printableLine(string(path)))
			}
			return nil
		})
	},
}

var projectDirRmCmd = &cobra.Command{
	Use:   "rm <key> [dir]",
	Short: "Disallow a directory (default: the current one)",
	Args:  cobra.RangeArgs(1, 2),
	RunE: func(cmd *cobra.Command, args []string) error {
		dir, err := argDirectory(args)
		if err != nil {
			return err
		}
		return withProject(cmd, args[0], func(database *sql.DB, p *types.Project) error {
			removed, err := db.NewDirectoryStore(database).Remove(p.ID, dir)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Removed from %s: %s\n", p.Key, printableLine(string(removed)))
			fmt.Fprintf(cmd.OutOrStdout(), "It no longer makes %s the project there, unless a listed parent does.\n", p.Key)
			fmt.Fprintln(cmd.OutOrStdout(), "Running checkers keep their permissions until stopped and woken.")
			return nil
		})
	},
}

// printAddedUse says which project dir, just added for key, now stands for.
func printAddedUse(out io.Writer, database *sql.DB, key types.ProjectKey, dir types.DirectoryPath) {
	if warning := tieWarning(db.NewDirectoryStore(database), key, dir); warning != "" {
		fmt.Fprintln(out, warning)
		return
	}
	fmt.Fprintln(out, "whack commands there, and agents that connect from now on, use this project, "+
		"unless a nearer directory says otherwise.")
}

// tieWarning says that dir, just added for key, does not settle the project
// there. It is empty if it does.
func tieWarning(store *db.DirectoryStore, key types.ProjectKey, dir types.DirectoryPath) string {
	others, err := store.AlsoListedBy(key, dir)
	if err != nil {
		// The directory is added: this only leaves what it stands for unknown.
		return fmt.Sprintf("Could not tell which project is used there: %v", err)
	}
	if len(others) == 0 {
		return ""
	}
	return fmt.Sprintf("Also listed by %s: whack commands there now need -p <key>, and agents are told to ask.",
		joinKeys(others, ", "))
}

// argDirectory returns the directory named by args, the current one by default.
// Only here is a relative path resolved: the store refuses one.
func argDirectory(args []string) (string, error) {
	dir := "."
	if len(args) > 1 {
		dir = args[1]
	}
	// Left for the store to expand, or to refuse if empty.
	if dir == "" || dir == "~" || strings.HasPrefix(dir, "~/") {
		return dir, nil
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("failed to resolve %q: %w", dir, err)
	}
	return abs, nil
}

// warnNoDirectory says that the project's commands and auto mode are not in
// effect while it has no allowed directory.
func warnNoDirectory(out io.Writer, database *sql.DB, p *types.Project) error {
	paths, err := db.NewDirectoryStore(database).List(p.ID)
	if err != nil {
		return err
	}
	if len(paths) == 0 {
		fmt.Fprintf(out, "Not in effect yet: %s has no allowed directory. Run `whack project dir add %s` in your project's directory.\n",
			p.Key, p.Key)
	}
	return nil
}

func init() {
	projectCmd.AddCommand(projectDirCmd)
	projectDirCmd.AddCommand(projectDirAddCmd)
	projectDirCmd.AddCommand(projectDirListCmd)
	projectDirCmd.AddCommand(projectDirRmCmd)
}
