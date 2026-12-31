// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package types

// EnvVar is an environment variable given to sandboxed checkers.
type EnvVar struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// ReadPath is a file or directory checkers read without being asked.
type ReadPath string

// SandboxEntries is what a project adds to the sandbox of its checkers.
type SandboxEntries struct {
	WriteDirs []DirectoryPath `json:"writeDirs"`
	Hosts     []string        `json:"hosts"`
	Env       []EnvVar        `json:"env"`
	ReadPaths []ReadPath      `json:"readPaths"`
}

// Empty reports whether nothing is added.
func (e SandboxEntries) Empty() bool {
	return len(e.ReadPaths)+len(e.WriteDirs)+len(e.Hosts)+len(e.Env) == 0
}

// InvalidEntry is a stored entry that is not used.
type InvalidEntry struct {
	// Kind is read, write, host or env.
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// Sandbox is how the checkers of a project are confined.
type Sandbox struct {
	Enabled      bool `json:"enabled"`
	RepoSettings bool `json:"repoSettings"`
	// DockerSocket is set apart from the entries, as it lifts the sandbox for
	// whatever uses Docker.
	DockerSocket bool `json:"dockerSocket"`
	SandboxEntries
}
