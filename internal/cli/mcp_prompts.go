// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"context"
	"embed"
	"fmt"
	"slices"
	"strings"
	"text/template"

	"github.com/gosusnp/whackamole/internal/types"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// The crew prompts. Each rule belongs in one of them only. A role's own rules
// are in <role>.md.
var (
	//go:embed prompts/*.md
	promptFiles embed.FS

	instructionsPrompt = readPrompt("instructions")
	// requestDoctorPrompt is sent as the user's own message.
	requestDoctorPrompt = strings.TrimSpace(readPrompt("request-doctor"))
	briefTemplate       = template.Must(template.New("brief").Parse(readPrompt("brief")))
	commandsTemplate    = template.Must(template.New("commands").Parse(readPrompt("commands")))
	projectTemplate     = template.Must(template.New("project").Parse(readPrompt("project")))
)

// readPrompt returns an embedded prompt that must exist.
func readPrompt(name string) string {
	text, err := promptFiles.ReadFile("prompts/" + name + ".md")
	if err != nil {
		panic(err)
	}
	return string(text)
}

// addUserPrompts adds the MCP prompts, which a client offers the user as
// commands. Claude Code runs this one as /whackamole:doctor, after the
// name install-claude-code registers.
func addUserPrompts(s *server.MCPServer) {
	const description = "Find what your checks need in the checker sandbox"
	s.AddPrompt(mcp.NewPrompt("doctor", mcp.WithPromptDescription(description)),
		func(context.Context, mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
			return mcp.NewGetPromptResult(description, []mcp.PromptMessage{
				mcp.NewPromptMessage(mcp.RoleUser, mcp.NewTextContent(requestDoctorPrompt)),
			}), nil
		})
}

// briefData fills the first prompt of a session that whack starts.
type briefData struct {
	Role     types.Role
	TaskID   types.TaskID
	Lead     types.Role
	LeadName string
}

// crewPrompt returns the rules for a session holding role. diagnosing is set for
// a checker on a doctor's task, which checks the sandbox rather than review.
func crewPrompt(role types.Role, diagnosing bool) (string, error) {
	// Other prompts sit beside the roles' and must not load as one.
	if !slices.Contains(types.Roles, role) {
		return "", fmt.Errorf("no prompt for role %q", role)
	}
	names := []string{"base"}
	switch {
	case role == types.RoleDoctor:
		names = append(names, "doctor")
	case role == types.RoleCoder:
		names = append(names, "changes", "coder")
	case diagnosing:
		names = append(names, "limits", "diagnostic")
	default:
		// checker is shared by the roles that review.
		names = append(names, "changes", "limits", "checker", string(role))
	}

	parts := make([]string, len(names))
	for i, name := range names {
		parts[i] = readPrompt(name)
	}
	return strings.Join(parts, "\n"), nil
}

// commandsPrompt returns the section of a role's rules that lists the project's
// commands.
func commandsPrompt(role types.Role, commands []types.ProjectCommand, sandboxed bool) (string, error) {
	data := struct {
		Checker, Doctor, Sandboxed bool
		Commands                   []types.ProjectCommand
	}{slices.Contains(types.CheckerRoles, role), role == types.RoleDoctor, sandboxed, commands}

	var b strings.Builder
	if err := commandsTemplate.Execute(&b, data); err != nil {
		return "", fmt.Errorf("failed to list the project commands: %w", err)
	}
	return b.String(), nil
}

// projectPrompt tells a session which project its directory is listed for. It is
// empty without one.
func projectPrompt(keys []types.ProjectKey) (string, error) {
	if len(keys) == 0 {
		return "", nil
	}
	var b strings.Builder
	if err := projectTemplate.Execute(&b, keys); err != nil {
		return "", fmt.Errorf("failed to name the project: %w", err)
	}
	return b.String(), nil
}

// serverInstructions returns what a session is told when it connects: how to
// get its rules, its project, then the user's configured instructions. Only a
// session that can be identified can register, so others get no rules.
// The configured text goes last: a client may cut long instructions short.
func serverInstructions(caller callerSession, project, configured string) string {
	var parts []string
	if caller.id != "" {
		parts = append(parts, instructionsPrompt)
	}
	for _, part := range []string{project, configured} {
		if part != "" {
			parts = append(parts, part)
		}
	}
	return strings.Join(parts, "\n")
}

func briefPrompt(data briefData) (string, error) {
	var b strings.Builder
	if err := briefTemplate.Execute(&b, data); err != nil {
		return "", fmt.Errorf("failed to write the brief: %w", err)
	}
	return b.String(), nil
}
