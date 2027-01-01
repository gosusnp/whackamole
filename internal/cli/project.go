// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"database/sql"
	"fmt"
	"text/tabwriter"

	"github.com/gosusnp/whackamole/internal/db"
	"github.com/gosusnp/whackamole/internal/types"
	"github.com/spf13/cobra"
)

var projectCmd = &cobra.Command{
	Use:     "project",
	Aliases: []string{"p"},
	Short:   "Manage projects",
}

var projectAddCmd = &cobra.Command{
	Use:   "add <name>",
	Short: "Add a new project",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		database, err := db.Open(getDBPath(cmd))
		if err != nil {
			return err
		}
		defer database.Close()

		key, _ := cmd.Flags().GetString("key")

		store := db.NewProjectStore(database)
		p, err := store.Create(args[0], types.ProjectKey(key))
		if err != nil {
			return err
		}

		fmt.Fprintf(cmd.OutOrStdout(), "Project created: %s (%s)\n", printableLine(p.Name), p.Key)
		return nil
	},
}

var projectListCmd = &cobra.Command{
	Use:   "list",
	Short: "List all projects",
	RunE: func(cmd *cobra.Command, args []string) error {
		database, err := db.Open(getDBPath(cmd))
		if err != nil {
			return err
		}
		defer database.Close()

		store := db.NewProjectStore(database)
		projects, err := store.List()
		if err != nil {
			return err
		}

		if len(projects) == 0 {
			fmt.Fprintln(cmd.OutOrStdout(), "No projects found.")
			return nil
		}

		w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
		fmt.Fprintln(w, "KEY\tNAME\tCREATED AT")
		for _, p := range projects {
			fmt.Fprintf(w, "%s\t%s\t%s\n", printableLine(string(p.Key)), printableLine(p.Name), p.CreatedAt.Format("2006-01-02 15:04:05"))
		}
		w.Flush()
		return nil
	},
}

var projectRmCmd = &cobra.Command{
	Use:   "rm <key>",
	Short: "Remove a project",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		key := types.ProjectKey(args[0])

		database, err := db.Open(getDBPath(cmd))
		if err != nil {
			return err
		}
		defer database.Close()

		store := db.NewProjectStore(database)
		p, err := store.GetByKey(key)
		if err != nil {
			return err
		}

		err = store.Delete(p.ID)
		if err != nil {
			return err
		}

		fmt.Fprintf(cmd.OutOrStdout(), "Project %s removed.\n", key)
		return nil
	},
}

var projectShowCmd = &cobra.Command{
	Use:   "show <key>",
	Short: "Show project details",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		key := types.ProjectKey(args[0])

		database, err := db.Open(getDBPath(cmd))
		if err != nil {
			return err
		}
		defer database.Close()

		store := db.NewProjectStore(database)
		p, err := store.GetByKey(key)
		if err != nil {
			return err
		}

		w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
		fmt.Fprintf(w, "ID:\t%d\n", p.ID)
		fmt.Fprintf(w, "Key:\t%s\n", printableLine(string(p.Key)))
		fmt.Fprintf(w, "Name:\t%s\n", printableLine(p.Name))
		fmt.Fprintf(w, "Created At:\t%s\n", p.CreatedAt.Format("2006-01-02 15:04:05"))
		fmt.Fprintf(w, "Updated At:\t%s\n", p.UpdatedAt.Format("2006-01-02 15:04:05"))
		fmt.Fprintf(w, "Checker Mode:\t%s\n", checkerMode(p.CheckerAutoMode))
		fmt.Fprintf(w, "Checker Sandbox:\t%s\n", onOff(p.CheckerSandbox))
		socket := onOff(p.CheckerDockerSocket)
		if p.CheckerDockerSocket && !p.CheckerSandbox {
			socket += " (no effect while the sandbox is off)"
		}
		fmt.Fprintf(w, "Checker Docker Socket:\t%s\n", socket)
		paths, err := db.NewDirectoryStore(database).List(p.ID)
		if err != nil {
			return err
		}
		if len(paths) == 0 {
			fmt.Fprintln(w, "Allowed Directories:\tnone")
		}
		for i, path := range paths {
			label := ""
			if i == 0 {
				label = "Allowed Directories:"
			}
			fmt.Fprintf(w, "%s\t%s\n", label, printableLine(string(path)))
		}
		w.Flush()
		return nil
	},
}

var projectCheckerModeCmd = &cobra.Command{
	Use:   "checker-mode <key> [default|auto]",
	Short: "Choose whether checkers ask before acting or run in auto mode",
	Long: `Show or choose the Claude Code permission mode of a project's checkers.

default: a checker asks you before doing anything not already allowed, and waits
until you answer.
auto: Claude Code's classifier approves or blocks such actions, so checkers wait
for you much less. It can allow something you would have refused. Where auto mode
is not available to you, checkers ask as in default.

The coder's permissions do not change. A change applies to checkers started or
woken afterwards. auto applies only in the project's allowed directories: see
"whack project dir".`,
	Args: cobra.RangeArgs(1, 2),
	RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) == 2 && args[1] != "default" && args[1] != "auto" {
			return fmt.Errorf("invalid checker mode %q: expected default or auto", args[1])
		}

		return withProject(cmd, args[0], func(database *sql.DB, p *types.Project) error {
			out := cmd.OutOrStdout()
			if len(args) == 1 {
				fmt.Fprintf(out, "Checkers of %s: %s\n", p.Key, checkerMode(p.CheckerAutoMode))
				if p.CheckerAutoMode {
					return warnNoDirectory(out, database, p)
				}
				return nil
			}

			store := db.NewProjectStore(database)
			if _, err := store.SetCheckerAutoMode(p.ID, args[1] == "auto"); err != nil {
				return err
			}
			if args[1] == "auto" {
				fmt.Fprintf(out, "Checkers of %s now use auto mode: Claude Code approves or blocks their actions instead of asking you.\n", p.Key)
				fmt.Fprintln(out, "This applies to checkers started or woken from now on, in the project's allowed directories.")
				// The same warnings as when auto mode is on first.
				if !p.CheckerSandbox {
					fmt.Fprintln(out, autoUnsandboxed)
				} else if p.CheckerDockerSocket && dockerSocketCanApply(p) {
					fmt.Fprintln(out, autoWithDockerSocket)
				}
				return warnNoDirectory(out, database, p)
			}
			fmt.Fprintf(out, "Checkers of %s now ask before anything not already allowed.\n", p.Key)
			fmt.Fprintln(out, "Running checkers keep their old mode until stopped and woken.")
			return nil
		})
	},
}

// checkerMode names a permission mode of checkers.
func checkerMode(auto bool) string {
	if auto {
		return "auto"
	}
	return "default"
}

func init() {
	rootCmd.AddCommand(projectCmd)
	projectCmd.AddCommand(projectAddCmd)
	projectCmd.AddCommand(projectListCmd)
	projectCmd.AddCommand(projectRmCmd)
	projectCmd.AddCommand(projectShowCmd)
	projectCmd.AddCommand(projectCheckerModeCmd)

	projectAddCmd.Flags().StringP("key", "k", "", "Project key (optional, will be generated if not provided)")
}
