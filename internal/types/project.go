// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package types

import (
	"fmt"
	"regexp"
	"time"
)

type ProjectID int64
type ProjectKey string

var projectKeyRegex = regexp.MustCompile(`^[a-z0-9-]+$`)

func (k ProjectKey) Validate() error {
	if k == "" {
		return fmt.Errorf("project key cannot be empty")
	}
	if !projectKeyRegex.MatchString(string(k)) {
		return fmt.Errorf("project key must be lowercase, alphanumeric, and may contain dashes")
	}
	return nil
}

type Project struct {
	ID        ProjectID  `json:"id"`
	Key       ProjectKey `json:"key"`
	Name      string     `json:"name"`
	CreatedAt time.Time  `json:"createdAt"`
	UpdatedAt time.Time  `json:"updatedAt"`
	// CheckerAutoMode starts the project's checkers in Claude Code's auto
	// permission mode, which approves or blocks what would otherwise prompt.
	CheckerAutoMode bool `json:"checkerAutoMode"`
	// CheckerSandbox runs the commands of the project's checkers in Claude
	// Code's sandbox.
	CheckerSandbox bool `json:"checkerSandbox"`
	// CheckerRepoSettings lets sandboxed checkers load the repository's Claude
	// Code settings.
	CheckerRepoSettings bool `json:"checkerRepoSettings"`
	// CheckerDockerSocket gives sandboxed checkers the Docker socket, which
	// lets the code they run get past the sandbox.
	CheckerDockerSocket bool `json:"checkerDockerSocket"`
}

// DirectoryPath is the absolute path of a directory allowed for a project.
type DirectoryPath string
