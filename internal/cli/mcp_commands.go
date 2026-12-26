// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"fmt"

	"github.com/gosusnp/whackamole/internal/db"
	"github.com/gosusnp/whackamole/internal/types"
)

// commandsFor returns the commands of the task's project for role. It is the one
// source of both the rules an agent reads and the permissions it gets. note
// says if some stored commands were left out.
func commandsFor(store *db.CommandStore, taskID types.TaskID, role types.Role) (commands []types.ProjectCommand, note string, err error) {
	commands, invalid, err := store.ListForTask(taskID, role)
	if err != nil {
		return nil, "", err
	}
	if len(invalid) > 0 {
		note = fmt.Sprintf("%d stored project command(s) failed the checks and are not used. "+
			"Tell the user, who can see which with `whack project command list <key>`.", len(invalid))
	}
	return commands, note, nil
}
