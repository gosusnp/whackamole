// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"database/sql"
	"fmt"
	"slices"
	"text/tabwriter"

	"github.com/gosusnp/whackamole/internal/db"
	"github.com/gosusnp/whackamole/internal/types"
	"github.com/spf13/cobra"
)

var projectCommandCmd = &cobra.Command{
	Use:   "command",
	Short: "Manage the commands agents use on a project, such as its tests",
	Long: `Manage the commands agents use on a project, such as its tests and linters.

Agents are told to use them. The checkers of a crew also run them without a
permission prompt, with whatever code is in the checkout at the time, so add only
commands you are ready to have run unattended, and none that changes files, such
as a formatter. The coder's permissions do not change. All this applies only in
the project's allowed directories: see "whack project dir".

A command runs exactly as written: add each variant you need. A change applies to
checkers started or woken afterwards.`,
}

var projectCommandAddCmd = &cobra.Command{
	Use:     "add <key> <command>",
	Short:   "Add a command",
	Example: `  whack project command add myapp 'make test' --desc "Go tests"`,
	Args:    cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		description, _ := cmd.Flags().GetString("desc")
		names, _ := cmd.Flags().GetStringSlice("role")
		roles := make([]types.Role, len(names))
		for i, name := range names {
			roles[i] = types.Role(name)
		}

		return withProject(cmd, args[0], func(database *sql.DB, p *types.Project) error {
			added, err := db.NewCommandStore(database).Add(types.ProjectCommand{
				ProjectID:   p.ID,
				Command:     types.CommandLine(args[1]),
				Description: description,
				Roles:       roles,
			})
			if err != nil {
				return err
			}

			fmt.Fprintf(cmd.OutOrStdout(), "Added to %s: %s (%s)\n", p.Key, added.Command, roleNames(added.Roles))
			checkers := slices.DeleteFunc(slices.Clone(types.CheckerRoles), func(r types.Role) bool {
				return len(added.Roles) > 0 && !slices.Contains(added.Roles, r)
			})
			if len(checkers) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "The coder is told to use it. This gives it no new permission.")
			} else {
				fmt.Fprintf(cmd.OutOrStdout(), "Run without asking by: %s. It runs whatever code is in the checkout.\n",
					types.JoinRoles(checkers))
				fmt.Fprintln(cmd.OutOrStdout(), "This applies to checkers started or woken from now on, "+
					"in the project's allowed directories.")
			}
			return warnNoDirectory(cmd.OutOrStdout(), database, p)
		})
	},
}

var projectCommandListCmd = &cobra.Command{
	Use:   "list <key>",
	Short: "List the commands",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return withProject(cmd, args[0], func(database *sql.DB, p *types.Project) error {
			commands, err := db.NewCommandStore(database).List(p.ID)
			if err != nil {
				return err
			}
			if len(commands) == 0 {
				fmt.Fprintf(cmd.OutOrStdout(), "No commands for %s.\n", p.Key)
				return nil
			}

			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			fmt.Fprintln(w, "COMMAND\tROLES\tDESCRIPTION")
			var failed []string
			for _, c := range commands {
				fmt.Fprintf(w, "%s\t%s\t%s\n", printableLine(string(c.Command)), printableLine(roleNames(c.Roles)), printableLine(c.Description))
				if err := db.CheckCommand(c); err != nil {
					failed = append(failed, fmt.Sprintf("Not used: %q: %v", c.Command, err))
				}
			}
			if err := w.Flush(); err != nil {
				return err
			}
			for _, line := range failed {
				fmt.Fprintln(cmd.OutOrStdout(), printableLine(line))
			}
			return warnNoDirectory(cmd.OutOrStdout(), database, p)
		})
	},
}

var projectCommandRmCmd = &cobra.Command{
	Use:   "rm <key> <command>",
	Short: "Remove a command",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		return withProject(cmd, args[0], func(database *sql.DB, p *types.Project) error {
			if err := db.NewCommandStore(database).Remove(p.ID, types.CommandLine(args[1])); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Removed from %s: %s\n", p.Key, args[1])
			fmt.Fprintln(cmd.OutOrStdout(), "Running checkers can still run it until stopped and woken.")
			return nil
		})
	},
}

// withProject opens the database and calls fn with the project of key.
func withProject(cmd *cobra.Command, key string, fn func(*sql.DB, *types.Project) error) error {
	database, err := db.Open(getDBPath(cmd))
	if err != nil {
		return err
	}
	defer database.Close()

	p, err := db.NewProjectStore(database, db.NewHistoryStore(database)).GetByKey(types.ProjectKey(key))
	if err != nil {
		return err
	}
	return fn(database, p)
}

// roleNames says which roles a command applies to.
func roleNames(roles []types.Role) string {
	if len(roles) == 0 {
		return "all roles"
	}
	return types.JoinRoles(roles)
}

func init() {
	projectCmd.AddCommand(projectCommandCmd)
	projectCommandCmd.AddCommand(projectCommandAddCmd)
	projectCommandCmd.AddCommand(projectCommandListCmd)
	projectCommandCmd.AddCommand(projectCommandRmCmd)

	projectCommandAddCmd.Flags().String("desc", "", "What the command does, so that agents know when to use it (required)")
	projectCommandAddCmd.Flags().StringSlice("role", nil,
		"A role it applies to: "+types.JoinRoles(types.CrewRoles)+" (repeatable; default: all)")
	_ = projectCommandAddCmd.MarkFlagRequired("desc")
}
