// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	_ "embed"
	"fmt"
	"strings"
	"text/template"

	"github.com/gosusnp/whackamole/internal/types"
)

// The crew prompts. Each rule belongs in one of them only.
var (
	//go:embed prompts/base.md
	basePrompt string
	//go:embed prompts/coder.md
	coderPrompt string
	//go:embed prompts/checker.md
	checkerPrompt string // shared by the roles that review
	//go:embed prompts/reviewer.md
	reviewerPrompt string
	//go:embed prompts/ux.md
	uxPrompt string
	//go:embed prompts/security.md
	securityPrompt string
	//go:embed prompts/architect.md
	architectPrompt string
	//go:embed prompts/prompt.md
	promptRolePrompt string
	//go:embed prompts/instructions.md
	instructionsPrompt string
	//go:embed prompts/brief.md
	briefText string

	briefTemplate = template.Must(template.New("brief").Parse(briefText))
)

// briefData fills the first prompt of a session that whack starts.
type briefData struct {
	Role      types.Role
	TaskID    types.TaskID
	CoderName string
}

// crewPrompt returns the rules for a session holding role.
func crewPrompt(role types.Role) (string, error) {
	var parts []string
	switch role {
	case types.RoleCoder:
		parts = []string{basePrompt, coderPrompt}
	case types.RoleReviewer:
		parts = []string{basePrompt, checkerPrompt, reviewerPrompt}
	case types.RoleUX:
		parts = []string{basePrompt, checkerPrompt, uxPrompt}
	case types.RoleSecurity:
		parts = []string{basePrompt, checkerPrompt, securityPrompt}
	case types.RoleArchitect:
		parts = []string{basePrompt, checkerPrompt, architectPrompt}
	case types.RolePrompt:
		parts = []string{basePrompt, checkerPrompt, promptRolePrompt}
	default:
		return "", fmt.Errorf("no prompt for role %q", role)
	}
	return strings.Join(parts, "\n"), nil
}

// serverInstructions returns what a session is told when it connects: how to
// get its rules, then the user's configured instructions. Only a session that
// can be identified can register, so others get the configured ones alone.
func serverInstructions(caller callerSession, configured string) string {
	if caller.id == "" {
		return configured
	}
	if configured == "" {
		return instructionsPrompt
	}
	return instructionsPrompt + "\n" + configured
}

func briefPrompt(data briefData) (string, error) {
	var b strings.Builder
	if err := briefTemplate.Execute(&b, data); err != nil {
		return "", fmt.Errorf("failed to write the brief: %w", err)
	}
	return b.String(), nil
}
