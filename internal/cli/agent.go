// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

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

		findings, err := db.NewFindingStore(database).List(types.TaskID(id), db.FindingFilter{})
		if err != nil {
			return err
		}

		printFindings(cmd.OutOrStdout(), types.TaskID(id), findings)
		return nil
	},
}

// printFindings lists what waits on the user first and closed findings last.
func printFindings(w io.Writer, taskID types.TaskID, findings []types.Finding) {
	if len(findings) == 0 {
		fmt.Fprintf(w, "No findings for task %d.\n", taskID)
		return
	}

	rank := func(f types.Finding) int {
		switch {
		case f.NeedsUser():
			return 0
		case f.State != types.FindingStateClosed:
			return 1
		default:
			return 2
		}
	}
	slices.SortStableFunc(findings, func(a, b types.Finding) int { return rank(a) - rank(b) })

	var counts [3]int
	for _, f := range findings {
		counts[rank(f)]++
	}
	fmt.Fprintf(w, "Task %d: %d waiting on you, %d in progress, %d closed\n", taskID, counts[0], counts[1], counts[2])

	field := func(label, value string) {
		if value != "" {
			fmt.Fprintf(w, "  %s: %s\n", label, strings.ReplaceAll(value, "\n", "\n    "))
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
		field("Where", f.Location)
		field("What", f.What)
		field("Assignee note", f.AssigneeNote)
		field("Owner note", f.OwnerNote)
		field("Question", f.UserQuestion)
		if f.UserAnswer != "" {
			field(fmt.Sprintf("Your answer (via %s)", f.AnsweredBy), f.UserAnswer)
		}
	}
}

func init() {
	rootCmd.AddCommand(agentCmd)
	agentCmd.AddCommand(agentFindingsCmd)
}
