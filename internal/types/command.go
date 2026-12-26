// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package types

// CommandLine is a shell command of a project, such as its test command.
type CommandLine string

// ProjectCommand is a command the agents of a project's crews are told to use.
// Checkers also run it without a permission prompt.
type ProjectCommand struct {
	ProjectID   ProjectID   `json:"projectId"`
	Command     CommandLine `json:"command"`
	Description string      `json:"description"` // tells agents when to use it
	Roles       []Role      `json:"roles"`       // empty means every role
}
