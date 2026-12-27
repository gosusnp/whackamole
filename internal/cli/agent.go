// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"fmt"
	"io"
	"strconv"
	"text/tabwriter"

	"github.com/gosusnp/whackamole/internal/db"
	"github.com/gosusnp/whackamole/internal/types"
	"github.com/spf13/cobra"
)

var agentCmd = &cobra.Command{
	Use:   "agent",
	Short: "Follow the agents working on tasks",
}

var agentFindingsCmd = &cobra.Command{
	Use:   "findings <taskId>",
	Short: "Show the review findings of a task",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := strconv.ParseInt(args[0], 10, 64)
		if err != nil {
			return fmt.Errorf("invalid task id: %s", args[0])
		}

		database, err := db.Open(getDBPath(cmd))
		if err != nil {
			return err
		}
		defer database.Close()

		findings, err := db.NewFindingStore(database, db.NewHistoryStore(database)).List(types.TaskID(id), db.FindingFilter{})
		if err != nil {
			return err
		}

		printFindings(cmd.OutOrStdout(), types.TaskID(id), findings)
		return nil
	},
}

var agentLsCmd = &cobra.Command{
	Use:   "ls <taskId>",
	Short: "Show who is on a task",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := strconv.ParseInt(args[0], 10, 64)
		if err != nil {
			return fmt.Errorf("invalid task id: %s", args[0])
		}

		database, err := db.Open(getDBPath(cmd))
		if err != nil {
			return err
		}
		defer database.Close()

		crew, err := db.NewSessionStore(database, db.NewHistoryStore(database)).List(types.TaskID(id))
		if err != nil {
			return err
		}
		if len(crew) == 0 {
			fmt.Fprintf(cmd.OutOrStdout(), "No sessions on task %d.\n", id)
			return nil
		}

		w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
		fmt.Fprintln(w, "ROLE\tNAME\tSESSION ID\tFOLDER")
		for _, c := range crew {
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", c.Role, printableLine(c.SessionName), printableLine(string(c.SessionID)), printableLine(c.Cwd))
		}
		return w.Flush()
	},
}

var agentReleaseCmd = &cobra.Command{
	Use:   "release <taskId> <role>",
	Short: "Free a role on a task so that another session can take it",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := strconv.ParseInt(args[0], 10, 64)
		if err != nil {
			return fmt.Errorf("invalid task id: %s", args[0])
		}

		database, err := db.Open(getDBPath(cmd))
		if err != nil {
			return err
		}
		defer database.Close()

		if err := db.NewSessionStore(database, db.NewHistoryStore(database)).Release(types.TaskID(id), types.Role(args[1])); err != nil {
			return err
		}

		fmt.Fprintf(cmd.OutOrStdout(), "Released %s on task %d.\n", args[1], id)
		return nil
	},
}

// printFindings lists what waits on the user first and closed findings last.
func printFindings(w io.Writer, taskID types.TaskID, findings []types.Finding) {
	if len(findings) == 0 {
		fmt.Fprintf(w, "No findings for task %d.\n", taskID)
		return
	}

	types.SortForUser(findings)

	var counts [3]int
	for _, f := range findings {
		counts[f.Rank()]++
	}
	fmt.Fprintf(w, "Task %d: %d waiting on you, %d in progress, %d closed\n", taskID, counts[0], counts[1], counts[2])

	field := func(label, value string) {
		if value != "" {
			fmt.Fprintf(w, "  %s: %s\n", label, indented(value))
		}
	}
	for _, f := range findings {
		state := string(f.State)
		if f.Resolution != "" {
			state += " (" + string(f.Resolution) + ")"
		}
		if f.FromUser {
			state += ", from your feedback"
		}
		if f.NeedsUser() {
			state += ", NEEDS YOU"
		}
		fmt.Fprintf(w, "\n%s %s: %s\n", f.ID, f.Kind, state)
		field("Assignee", string(f.Assignee))
		field("Where", printableLine(f.Location))
		field("What", f.What)
		field("Assignee note", f.AssigneeNote)
		field("Owner note", f.OwnerNote)
		field("Question", f.UserQuestion)
		if f.UserAnswer != "" {
			field(fmt.Sprintf("Your answer (via %s)", f.Owner), f.UserAnswer)
		}
	}
}

func init() {
	rootCmd.AddCommand(agentCmd)
	agentCmd.AddCommand(agentFindingsCmd)
	agentCmd.AddCommand(agentLsCmd)
	agentCmd.AddCommand(agentReleaseCmd)
}
