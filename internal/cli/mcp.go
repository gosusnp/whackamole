// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/gosusnp/whackamole/internal"
	"github.com/gosusnp/whackamole/internal/db"
	"github.com/gosusnp/whackamole/internal/types"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/spf13/cobra"
)

var mcpCmd = &cobra.Command{
	Use:   "mcp",
	Short: "Start the MCP server",
	RunE: func(cmd *cobra.Command, args []string) error {
		return startMCPServer(cmd)
	},
}

var mcpServeCmd = &cobra.Command{
	Use:   "serve",
	Short: "Start the MCP server (alias for 'whack mcp')",
	RunE: func(cmd *cobra.Command, args []string) error {
		return startMCPServer(cmd)
	},
}

var mcpInstallClaudeCodeCmd = &cobra.Command{
	Use:   "install-claude-code",
	Short: "Register whack's MCP server with Claude Code and deny agents the whack command",
	Long: `Register whack's MCP server with Claude Code for all your projects, and add the
deny rule "` + deniedWhack + `" to your Claude Code user settings, so that agents use
the MCP tools. The rule applies to every Claude Code session of yours.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		return installClaudeCode(cmd)
	},
}

func init() {
	mcpCmd.AddCommand(mcpServeCmd)
	mcpCmd.AddCommand(mcpInstallClaudeCodeCmd)
	rootCmd.AddCommand(mcpCmd)
}

func installClaudeCode(cmd *cobra.Command) error {
	whackPath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("failed to resolve whack executable path: %w", err)
	}

	claudePath, err := exec.LookPath("claude")
	if err != nil {
		return fmt.Errorf("claude CLI not found in PATH: %w", err)
	}

	// The usage text would bury the errors below.
	cmd.SilenceUsage = true

	// Read the settings before registering, so that a file that cannot be
	// edited changes nothing.
	settingsPath, err := claudeSettingsPath()
	if err != nil {
		return err
	}
	if _, err := planDenyRule(settingsPath, deniedWhack); err != nil {
		return fmt.Errorf("could not read %s: %w. Nothing was changed. Fix the file and run this again, "+
			"or add %q to permissions.deny by hand", settingsPath, err, deniedWhack)
	}

	serverArgs := []string{"mcp", "serve"}
	// What set the database the server must be given. It reads the home file
	// itself, but gets no --config.
	databaseFrom := ""
	switch {
	case cmd.Flags().Changed("database"):
		databaseFrom = "--database"
	case cfgFile != "" && configDatabase != "":
		databaseFrom = "The database in --config"
	}
	if databaseFrom != "" {
		// The server is started in whichever project uses it.
		database, err := filepath.Abs(getDBPath(cmd))
		if err != nil {
			return fmt.Errorf("failed to resolve the database path: %w", err)
		}
		serverArgs = append(serverArgs, "--database", database)
	}
	if err := registerMCPServer(cmd, claudePath, append([]string{whackPath}, serverArgs...), databaseFrom); err != nil {
		return err
	}

	// Read again: the file may have changed while claude ran.
	deny, err := planDenyRule(settingsPath, deniedWhack)
	if err == nil && deny.data != nil {
		err = deny.write()
	}
	if err != nil {
		return fmt.Errorf("whackamole is registered, but the deny rule was not added: %w. "+
			"Add %q to permissions.deny in %s by hand", err, deniedWhack, settingsPath)
	}
	if deny.data == nil {
		fmt.Fprintf(cmd.OutOrStdout(), "The deny rule %q is already in %s.\n", deniedWhack, settingsPath)
		return nil
	}
	fmt.Fprintf(cmd.OutOrStdout(), "Added the deny rule %q to %s.\n"+
		"Claude Code agents in every project on this machine can no longer run the whack command; "+
		"they use the MCP tools. To undo, remove that line from permissions.deny.\n", deniedWhack, settingsPath)
	return nil
}

// registerMCPServer adds command to Claude Code as the whackamole MCP server of
// the user, so that it is there wherever the deny rule applies. A server already
// registered is left as it is.
func registerMCPServer(cmd *cobra.Command, claudePath string, command []string, databaseFrom string) error {
	args := append([]string{"mcp", "add", "--scope", "user", "whackamole", "--"}, command...)
	var output bytes.Buffer
	add := exec.Command(claudePath, args...)
	add.Stdout = &output
	add.Stderr = &output
	err := add.Run()
	if err != nil && strings.Contains(output.String(), "already exists") {
		fmt.Fprintln(cmd.OutOrStdout(), "whackamole is already registered for all your projects; left unchanged. "+
			"To replace it: claude mcp remove whackamole -s user, then run this again.")
		if databaseFrom != "" {
			fmt.Fprintln(cmd.OutOrStdout(), databaseFrom+" was not applied.")
		}
		return nil
	}
	if err != nil {
		fmt.Fprint(cmd.ErrOrStderr(), output.String())
		return fmt.Errorf("failed to register whack with Claude Code: %w", err)
	}
	fmt.Fprint(cmd.OutOrStdout(), output.String())
	return nil
}

// askUser makes Claude Code ask the user on every call of a tool, whatever its
// permission mode and allow rules. Other MCP clients may not.
func askUser(t *mcp.Tool) {
	t.Meta = mcp.NewMetaFromMap(map[string]any{"anthropic/requiresUserInteraction": true})
}

func startMCPServer(cmd *cobra.Command) error {
	s, err := createMCPServer(getDBPath(cmd))
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "Starting whackAmole MCP server version %s\n", internal.Version)
	return server.ServeStdio(s)
}

func createMCPServer(path string) (*server.MCPServer, error) {
	database, err := db.Open(path)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	configStore := db.NewConfigStore(database)
	config, _ := configStore.GetConfig(types.ConfigKeyMCPInstructions)
	var configured string
	if config != nil {
		configured = config.Value
	}
	caller := currentSession()

	directories := db.NewDirectoryStore(database)
	// Without the line the server still works, so a failed lookup only drops it.
	var project string
	keys, _, err := directories.ProjectsFor(caller.cwd)
	if err == nil {
		project, err = projectPrompt(keys)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "whack: no project for this directory: %v\n", err)
	}

	var options []server.ServerOption
	options = append(options, server.WithLogging())
	if instructions := serverInstructions(caller, project, configured); instructions != "" {
		options = append(options, server.WithInstructions(instructions))
	}

	s := server.NewMCPServer(
		"whackAmole",
		internal.Version,
		options...,
	)

	history := db.NewHistoryStore(database)
	taskStore := db.NewTaskStore(database, history)
	projectStore := db.NewProjectStore(database, history)
	sessionStore := db.NewSessionStore(database, history)

	s.AddTool(mcp.NewTool("list_tasks",
		mcp.WithDescription("List tasks for a project"),
		mcp.WithString("projectKey", mcp.Required(), mcp.Description("The Key of the project")),
	), listTasksHandler(taskStore, projectStore))

	s.AddTool(mcp.NewTool("show_project",
		mcp.WithDescription("Show detailed information for a project"),
		mcp.WithString("projectKey", mcp.Required(), mcp.Description("The Key of the project")),
	), showProjectHandler(projectStore))

	s.AddTool(mcp.NewTool("show_task",
		mcp.WithDescription("Show detailed information for a task"),
		mcp.WithNumber("taskId", mcp.Required(), mcp.Description("The ID of the task")),
	), showTaskHandler(taskStore, sessionStore))

	s.AddTool(mcp.NewTool("add_task",
		mcp.WithDescription("Add a new task to a project"),
		mcp.WithString("projectKey", mcp.Required(), mcp.Description("The Key of the project")),
		mcp.WithString("name", mcp.Required(), mcp.Description("The name of the task")),
		mcp.WithString("description", mcp.Description("The description of the task (supports Markdown)")),
		mcp.WithString("type", mcp.Description("The type of the task (feat, bug, docs, refactor, chore)")),
		mcp.WithString("status", mcp.Description("The status of the task (notStarted, inProgress, review, blocked). Defaults to notStarted")),
	), addTaskHandler(taskStore, projectStore))

	s.AddTool(mcp.NewTool("update_task",
		mcp.WithDescription("Update an existing task"),
		mcp.WithNumber("taskId", mcp.Required(), mcp.Description("The ID of the task")),
		mcp.WithString("name", mcp.Description("The new name of the task")),
		mcp.WithString("description", mcp.Description("The new description of the task (supports Markdown)")),
		mcp.WithString("type", mcp.Description("The new type of the task (feat, bug, docs, refactor, chore)")),
		mcp.WithString("status", mcp.Description("The new status of the task (notStarted, inProgress, review, blocked). To complete or close a task, use close_task")),
	), updateTaskHandler(taskStore))

	s.AddTool(mcp.NewTool("close_task",
		mcp.WithDescription("Mark a task completed or closed. Only call this when the user asks you to. "+
			"Finishing your own work is not that: set the status to review with update_task."),
		mcp.WithNumber("taskId", mcp.Required(), mcp.Description("The ID of the task")),
		mcp.WithString("status", mcp.Required(), mcp.Description("completed or closed")),
		askUser,
	), closeTaskHandler(taskStore))

	s.AddTool(mcp.NewTool("remove_task",
		mcp.WithDescription("Permanently delete a task and its findings. Only call this when the user asks you to."),
		mcp.WithNumber("taskId", mcp.Required(), mcp.Description("The ID of the task to remove")),
		askUser,
	), removeTaskHandler(taskStore))

	addFindingTools(s, db.NewFindingStore(database, history), caller)
	commands := db.NewCommandStore(database)
	grantor := grantor{projects: projectStore, commands: commands, directories: directories, sandboxes: db.NewSandboxStore(database)}
	addSessionTools(s, sessionStore, grantor, caller)
	plans := db.NewPlanStore(database, history)
	addPlanTools(s, plans, caller)
	addCrewTools(s, sessionStore, grantor, plans, caller)
	addUserPrompts(s)

	return s, nil
}

func listTasksHandler(taskStore *db.TaskStore, projectStore *db.ProjectStore) func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		key, err := request.RequireString("projectKey")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		p, err := projectStore.GetByKey(types.ProjectKey(key))
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		tasks, err := taskStore.ListByProject(p.ID, true)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		if len(tasks) == 0 {
			return mcp.NewToolResultText("No tasks found for this project."), nil
		}

		var result string
		for _, t := range tasks {
			result += fmt.Sprintf("ID: %d, Name: %s, Status: %s, Type: %s\n", t.ID, printableLine(t.Name), t.Status, t.Type)
		}

		return mcp.NewToolResultText(result), nil
	}
}

func showProjectHandler(projectStore *db.ProjectStore) func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		key, err := request.RequireString("projectKey")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		p, err := projectStore.GetByKey(types.ProjectKey(key))
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		result := fmt.Sprintf("ID: %d\nKey: %s\nName: %s\nCreated At: %s\nUpdated At: %s\n",
			p.ID, p.Key, p.Name, p.CreatedAt, p.UpdatedAt)

		return mcp.NewToolResultText(result), nil
	}
}

func showTaskHandler(taskStore *db.TaskStore, sessionStore *db.SessionStore) func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		taskID, err := request.RequireFloat("taskId")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		t, err := taskStore.Get(types.TaskID(taskID))
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		result := fmt.Sprintf("ID: %d\nProject ID: %d\nName: %s\nType: %s\nStatus: %s\nCreated At: %s\nUpdated At: %s\n",
			t.ID, t.ProjectID, printableLine(t.Name), t.Type, t.Status, t.CreatedAt, t.UpdatedAt)

		crew, err := sessionStore.List(t.ID)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		result += formatPlan(t)
		if len(crew) > 0 {
			result += "Crew (recorded names; message by the name find_crew gives):\n"
			for _, c := range crew {
				result += fmt.Sprintf("  %s: %s\n", c.Role, c.SessionName)
			}
		}

		// Last, so that its lines cannot pass for the fields above. Not indented:
		// an agent may write it back.
		result += "Description (all that follows):\n" + t.Description

		return mcp.NewToolResultText(result), nil
	}
}

func addTaskHandler(taskStore *db.TaskStore, projectStore *db.ProjectStore) func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		key, err := request.RequireString("projectKey")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		name, err := request.RequireString("name")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		p, err := projectStore.GetByKey(types.ProjectKey(key))
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		desc := request.GetString("description", "")
		tTypeStr := request.GetString("type", "")
		statusStr := request.GetString("status", "")

		t, err := taskStore.CreateByAgent(p.ID, name, desc, types.TaskType(tTypeStr), types.TaskStatus(statusStr))
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		return mcp.NewToolResultText(fmt.Sprintf("Task created: %d - %s", t.ID, t.Name)), nil
	}
}

func updateTaskHandler(taskStore *db.TaskStore) func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		taskID, err := request.RequireFloat("taskId")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		tID := types.TaskID(taskID)

		// Write only the given fields, so parallel updates don't undo each other.
		args := request.GetArguments()
		updates := map[string]any{}
		for _, field := range []string{"name", "description", "type", "status"} {
			if val, ok := args[field].(string); ok {
				updates[field] = val
			}
		}

		t, err := taskStore.PatchByAgent(tID, updates)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		result := fmt.Sprintf("Task %d updated.", tID)
		if _, ok := updates["status"]; ok && t.Status == types.TaskStatusReview {
			result += openStepsWarning(t) + openReviewsWarning(t)
		}
		return mcp.NewToolResultText(result), nil
	}
}

func closeTaskHandler(taskStore *db.TaskStore) func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		taskID, err := request.RequireFloat("taskId")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		status, err := request.RequireString("status")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		t, err := taskStore.CloseByAgent(types.TaskID(taskID), types.TaskStatus(status))
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		return mcp.NewToolResultText(fmt.Sprintf("Task %d is now %s.", t.ID, t.Status)), nil
	}
}

func removeTaskHandler(taskStore *db.TaskStore) func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		taskID, err := request.RequireFloat("taskId")
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		tID := types.TaskID(taskID)
		if err := taskStore.Delete(tID); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}

		return mcp.NewToolResultText(fmt.Sprintf("Task %d removed.", tID)), nil
	}
}
