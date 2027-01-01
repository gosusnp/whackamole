// Copyright 2026 Jimmy Ma
// SPDX-License-Identifier: MIT

package cli

import (
	"database/sql"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/gosusnp/whackamole/internal/db"
	"github.com/gosusnp/whackamole/internal/types"
	"github.com/spf13/cobra"
)

// sandboxAppliesNext is when a change to the sandbox takes effect.
const sandboxAppliesNext = "This applies to checkers started or woken from now on. " + keptByRunning

const keptByRunning = "Running checkers keep their old sandbox settings until stopped and woken."

// sandboxOffNoEffect is how every place names what applies only with the sandbox.
const sandboxOffNoEffect = "No effect while the sandbox is off"

// printAppliesNext says when a change to what only the sandbox uses takes effect.
func printAppliesNext(out io.Writer, p *types.Project) {
	if p.CheckerSandbox {
		fmt.Fprintln(out, sandboxAppliesNext)
		return
	}
	fmt.Fprintln(out, sandboxOffNoEffect+": saved for when it is on. "+keptByRunning)
}

// printSandboxOff says what checkers can do without the sandbox.
func printSandboxOff(out io.Writer, p *types.Project) {
	fmt.Fprintln(out, "In the allowed directories, checkers now run project commands unsandboxed, with whatever code is there. "+
		"It can read credential and .env files, write files, reach any host and use Docker.")
	fmt.Fprintln(out, "Checkers also load the repository's Claude Code settings, so its hooks run and its allow rules can approve commands. "+
		"Their edit tools are denied only in the worktrees that exist when they start.")
	if p.CheckerAutoMode {
		fmt.Fprintln(out, autoUnsandboxed)
	}
}

var projectSandboxCmd = &cobra.Command{
	Use:   "sandbox",
	Short: "Confine the commands of a project's checkers",
	Long: `Choose how Claude Code's sandbox confines a project's checkers. It is on by
default. Their commands can write in their working directory and temporary
directories, and reach no network host but this machine's own. Your own Claude
Code settings also apply, and can allow more. It limits mistakes and hostile
code, but is not a security boundary.

What you add, the repository settings choice and the Docker socket have no
effect while the sandbox is off. They are kept for when it is on.

What you add, and turning it off, apply in the project's allowed directories
(see "whack project dir"). Elsewhere checkers are sandboxed with nothing added.

To find what your checks need, run /whackamole:doctor in a new Claude Code
session, in one of the project's allowed directories.`,
}

var projectSandboxShowCmd = &cobra.Command{
	Use:   "show <key>",
	Short: "Show the sandbox settings",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return withProject(cmd, args[0], func(database *sql.DB, p *types.Project) error {
			out := cmd.OutOrStdout()
			entries, invalid, err := db.NewSandboxStore(database).List(p.ID)
			if err != nil {
				return err
			}
			fmt.Fprintf(out, "Sandbox: %s\n", onOff(p.CheckerSandbox))
			fmt.Fprintf(out, "Repository settings: %s\n", repoSettingsState(p, p.CheckerRepoSettings))
			if p.CheckerDockerSocket {
				if !p.CheckerSandbox {
					fmt.Fprint(out, "Docker socket: on. ")
					noteDockerSocket(out, p)
				} else if _, err := findDockerSocket(); err != nil {
					fmt.Fprintf(out, "Docker socket: not available: %v\n", err)
				} else {
					fmt.Fprintln(out, "Docker socket: allowed")
				}
			}
			if entries.Empty() {
				fmt.Fprintln(out, "Added: nothing")
			} else if !p.CheckerSandbox {
				fmt.Fprintln(out, "Added. "+sandboxOffNoEffect+":")
			}
			printSandboxEntries(out, entries)
			for _, e := range invalid {
				fmt.Fprintf(out, "Not used: %s %s: %s\n", e.Kind, printableLine(e.Name), printableLine(e.Reason))
			}
			printSandboxWarnings(out, db.SandboxWarnings(entries, getDBPath(cmd)))
			if err := checkSandbox(); p.CheckerSandbox && err != nil {
				fmt.Fprintf(out, "Checkers will not start on this machine: %v\n", err)
			}
			if err := noteNoSandboxDirectory(out, database, p); err != nil {
				return err
			}
			// Last, as the list is long and the same for every project.
			if p.CheckerSandbox {
				fmt.Fprintln(out, "Blocked from reading, unless the checkout is inside or a read path names it:")
			} else {
				fmt.Fprintln(out, "Blocked from reading, unless the checkout is inside:")
				fmt.Fprintln(out, "With the sandbox off, code run by project commands can still read these.")
			}
			for _, name := range db.CredentialPaths {
				fmt.Fprintf(out, "  ~/%s\n", name)
			}
			// Only the sandbox re-opens the example file.
			except := ""
			if p.CheckerSandbox {
				except = fmt.Sprintf(" (commands can read %s)", envExample)
			}
			fmt.Fprintf(out, "Also blocked: %s under ~ or the checkout%s.\n", strings.Join(db.EnvFiles, ", "), except)
			return nil
		})
	},
}

func sandboxSwitchCmd(on bool) *cobra.Command {
	short := "Turn the sandbox on"
	if !on {
		short = "Turn the sandbox off"
	}
	return &cobra.Command{
		Use:   onOff(on) + " <key>",
		Short: short,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return withProject(cmd, args[0], func(database *sql.DB, p *types.Project) error {
				store := db.NewProjectStore(database)
				p, err := store.SetCheckerSandbox(p.ID, on)
				if err != nil {
					return err
				}
				out := cmd.OutOrStdout()
				fmt.Fprintf(out, "Sandbox of %s checkers: %s\n", p.Key, onOff(on))
				if !on {
					printSandboxOff(out, p)
					entries, _, err := db.NewSandboxStore(database).List(p.ID)
					if err != nil {
						return err
					}
					if !entries.Empty() {
						fmt.Fprintln(out, sandboxOffNoEffect+": the saved paths, hosts and variables.")
					}
					if p.CheckerDockerSocket {
						fmt.Fprint(out, "Docker socket: on. ")
						noteDockerSocket(out, p)
					}
				} else if err := checkSandbox(); err != nil {
					fmt.Fprintf(out, "Checkers will not start on this machine: %v\n", err)
				}
				// The sandbox coming on brings a Docker socket set earlier with it.
				socket := on && p.CheckerDockerSocket
				if socket {
					warnDockerSocket(out, p)
					noteDockerSocket(out, p)
				}
				fmt.Fprintln(out, sandboxAppliesNext)
				// On is what checkers get anywhere, unless there is a socket.
				if on && !socket {
					return nil
				}
				return noteNoSandboxDirectory(out, database, p)
			})
		},
	}
}

var projectSandboxRepoCmd = &cobra.Command{
	Use:   "repo-settings <key> <load|ignore>",
	Short: "Choose whether sandboxed checkers load the repository's Claude Code settings",
	Long: `Sandboxed checkers ignore the .claude settings of the repository, and load its
CLAUDE.md files. Loading the settings lets the repository run hooks outside the
sandbox and change what it allows.`,
	Args: cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		if args[1] != "load" && args[1] != "ignore" {
			return fmt.Errorf("invalid choice %q: expected load or ignore", args[1])
		}
		load := args[1] == "load"
		return withProject(cmd, args[0], func(database *sql.DB, p *types.Project) error {
			store := db.NewProjectStore(database)
			if _, err := store.SetCheckerRepoSettings(p.ID, load); err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "Repository settings for %s checkers: %s\n", p.Key, repoSettingsState(p, load))
			if load {
				fmt.Fprintln(out, "With the sandbox on, a repository can then get around it. Do this only for code you trust.")
			}
			printAppliesNext(out, p)
			if !load {
				return nil
			}
			return noteNoSandboxDirectory(out, database, p)
		})
	},
}

var projectDockerSocketCmd = &cobra.Command{
	Use:   "docker-socket <key> [on|off]",
	Short: "Let sandboxed checkers use the Docker socket, as testcontainers needs",
	Long: `Give a project's sandboxed checkers the Docker socket, so that tests can
start containers, such as with testcontainers. It is off by default. Without a
value, show the setting.

With it on, code run by checkers can get full access to your user account and
the network, through Docker. Checkers are denied the docker command, which does
not limit that code.

macOS only. It applies in the project's allowed directories, to checkers started
or woken afterwards. It has no effect while the sandbox is off, which already
lets checkers' commands reach Docker.`,
	Args: cobra.RangeArgs(1, 2),
	RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) == 2 && args[1] != "on" && args[1] != "off" {
			return fmt.Errorf("invalid choice %q: expected on or off", args[1])
		}
		return withProject(cmd, args[0], func(database *sql.DB, p *types.Project) error {
			out := cmd.OutOrStdout()
			if len(args) == 1 {
				fmt.Fprintf(out, "Docker socket for %s checkers: %s\n", p.Key, onOff(p.CheckerDockerSocket))
				if !p.CheckerDockerSocket {
					noteDockerReachable(out, p)
					return nil
				}
				noteDockerSocket(out, p)
				return noteNoSandboxDirectory(out, database, p)
			}
			on := args[1] == "on"
			store := db.NewProjectStore(database)
			p, err := store.SetCheckerDockerSocket(p.ID, on)
			if err != nil {
				return err
			}
			fmt.Fprintf(out, "Docker socket for %s checkers: %s\n", p.Key, onOff(on))
			if !on {
				fmt.Fprintln(out, "Running checkers keep the Docker socket until stopped and woken.")
				noteDockerReachable(out, p)
				return nil
			}
			warnDockerSocket(out, p)
			noteDockerSocket(out, p)
			// The note above already says it has no effect.
			if p.CheckerSandbox {
				fmt.Fprintln(out, sandboxAppliesNext)
			} else {
				fmt.Fprintln(out, "Saved for when the sandbox is on. "+keptByRunning)
			}
			return noteNoSandboxDirectory(out, database, p)
		})
	},
}

// autoUnsandboxed is said when a project has auto mode and no sandbox.
const autoUnsandboxed = "With auto mode on, only Claude Code's classifier stands between a misled checker and your account."

// autoWithDockerSocket is said when a project has both.
const autoWithDockerSocket = "With auto mode on too, only Claude Code's classifier stands between a misled checker and your account."

// dockerSocketCanApply reports whether p's checkers could get the Docker
// socket. A socket that is only missing may appear later.
func dockerSocketCanApply(p *types.Project) bool {
	_, err := findDockerSocket()
	return p.CheckerSandbox && !errors.Is(err, errNotMacOS)
}

// warnDockerSocket says what the socket opens, unless it can never apply to p.
func warnDockerSocket(out io.Writer, p *types.Project) {
	if !dockerSocketCanApply(p) {
		return
	}
	fmt.Fprintln(out, "Warning: code run by checkers can now get full access to your user account and the network, through the Docker socket.")
	if p.CheckerAutoMode {
		fmt.Fprintln(out, autoWithDockerSocket)
	}
}

// noteDockerReachable says that turning the socket off keeps nothing from Docker
// while the sandbox is off.
func noteDockerReachable(out io.Writer, p *types.Project) {
	if !p.CheckerSandbox {
		fmt.Fprintln(out, "The sandbox is off, so checkers' commands in the allowed directories can reach Docker whatever this is set to.")
	}
}

// noteDockerSocket says why the socket, turned on, has no effect.
func noteDockerSocket(out io.Writer, p *types.Project) {
	if !p.CheckerSandbox {
		fmt.Fprintln(out, sandboxOffNoEffect+", which already lets checkers' commands in the allowed directories reach Docker.")
	} else if _, err := findDockerSocket(); err != nil {
		fmt.Fprintf(out, "Checkers get no Docker access: %v\n", err)
	}
}

var projectSandboxAddCmd = &cobra.Command{
	Use:   "add <key>",
	Short: "Let sandboxed checkers read a path, write a directory, reach a host or get a variable",
	Long: `Add to what a project's sandboxed checkers can do.

Nothing added has any effect while the sandbox is off.

Checkers read a read path, a file or directory, without asking. It does not limit
what else they can read. Their Read tool can then also read files there that your
own sandbox denyRead protects.

Blocked files (see "whack project sandbox show") stay blocked, unless a read
path names the blocked path itself, such as ~/.npmrc or ~/.aws. A .env file
named this way is readable by programs, such as tests: the Read tool, and a
command naming the file, are still refused.`,
	Example: "  whack project sandbox add myapp --write ~/.cache/checkers --env GOCACHE=$HOME/.cache/checkers\n" +
		"  whack project sandbox add myapp --read ~/go/pkg/mod\n" +
		"  whack project sandbox add myapp --host proxy.golang.org",
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		entries, err := flagEntries(cmd, true)
		if err != nil {
			return err
		}
		return withProject(cmd, args[0], func(database *sql.DB, p *types.Project) error {
			added, err := db.NewSandboxStore(database).Add(p.ID, entries)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "Added to the sandbox of %s:\n", p.Key)
			printSandboxEntries(out, added)
			printSandboxWarnings(out, db.SandboxWarnings(added, getDBPath(cmd)))
			printAppliesNext(out, p)
			return noteNoSandboxDirectory(out, database, p)
		})
	},
}

var projectSandboxRmCmd = &cobra.Command{
	Use:     "rm <key>",
	Short:   "Remove paths, hosts or variables",
	Example: "  whack project sandbox rm myapp --host proxy.golang.org --env GOCACHE",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		entries, err := flagEntries(cmd, false)
		if err != nil {
			return err
		}
		return withProject(cmd, args[0], func(database *sql.DB, p *types.Project) error {
			if err := db.NewSandboxStore(database).Remove(p.ID, entries); err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "Removed from the sandbox of %s:\n", p.Key)
			printSandboxNames(out, entries)
			printAppliesNext(out, p)
			return nil
		})
	},
}

// flagEntries returns the entries named by the flags. A variable needs a value
// to be added, and is only named to be removed.
func flagEntries(cmd *cobra.Command, withValues bool) (types.SandboxEntries, error) {
	var entries types.SandboxEntries
	// Arrays, not slices: a comma may be part of a path or a value.
	reads, _ := cmd.Flags().GetStringArray("read")
	dirs, _ := cmd.Flags().GetStringArray("write")
	hosts, _ := cmd.Flags().GetStringArray("host")
	env, _ := cmd.Flags().GetStringArray("env")

	for _, path := range reads {
		path, err := argPath(path)
		if err != nil {
			return entries, err
		}
		entries.ReadPaths = append(entries.ReadPaths, types.ReadPath(path))
	}
	for _, dir := range dirs {
		dir, err := argPath(dir)
		if err != nil {
			return entries, err
		}
		entries.WriteDirs = append(entries.WriteDirs, types.DirectoryPath(dir))
	}
	entries.Hosts = hosts
	for _, v := range env {
		name, value, found := strings.Cut(v, "=")
		if withValues && !found {
			return entries, fmt.Errorf("invalid variable %q: expected NAME=VALUE", v)
		}
		entries.Env = append(entries.Env, types.EnvVar{Name: name, Value: value})
	}
	return entries, nil
}

// argPath resolves a relative path, as only the CLI knows what it is relative
// to. The rest is left for the store to expand, or to refuse if empty.
func argPath(path string) (string, error) {
	if path == "" || path == "~" || strings.HasPrefix(path, "~/") {
		return path, nil
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("failed to resolve %q: %w", path, err)
	}
	return abs, nil
}

func printSandboxEntries(out io.Writer, e types.SandboxEntries) {
	for _, p := range e.ReadPaths {
		fmt.Fprintf(out, "  read   %s\n", printableLine(string(p)))
	}
	for _, d := range e.WriteDirs {
		fmt.Fprintf(out, "  write  %s\n", printableLine(string(d)))
	}
	for _, h := range e.Hosts {
		fmt.Fprintf(out, "  host   %s\n", printableLine(h))
	}
	for _, v := range e.Env {
		fmt.Fprintf(out, "  env    %s=%s\n", printableLine(v.Name), printableLine(v.Value))
	}
}

// printSandboxNames prints entries as named to be removed.
func printSandboxNames(out io.Writer, e types.SandboxEntries) {
	for _, p := range e.ReadPaths {
		fmt.Fprintf(out, "  read   %s\n", printableLine(string(p)))
	}
	for _, d := range e.WriteDirs {
		fmt.Fprintf(out, "  write  %s\n", printableLine(string(d)))
	}
	for _, h := range e.Hosts {
		fmt.Fprintf(out, "  host   %s\n", printableLine(h))
	}
	for _, v := range e.Env {
		fmt.Fprintf(out, "  env    %s\n", printableLine(v.Name))
	}
}

// noteNoSandboxDirectory says that what was set for the sandbox is not in effect
// while the project has no allowed directory.
func noteNoSandboxDirectory(out io.Writer, database *sql.DB, p *types.Project) error {
	paths, err := db.NewDirectoryStore(database).List(p.ID)
	if err != nil {
		return err
	}
	if len(paths) == 0 {
		fmt.Fprintf(out, "%[1]s has no allowed directory: checkers are sandboxed with nothing added, and these settings "+
			"apply nowhere. Run `whack project dir add %[1]s` in your project's directory.\n", p.Key)
	}
	return nil
}

func printSandboxWarnings(out io.Writer, warnings []string) {
	for _, w := range warnings {
		fmt.Fprintf(out, "Warning: %s\n", printableLine(w))
	}
}

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

// repoSettingsState says whether p's checkers load the repository's settings,
// with saved as the choice. Without the sandbox they always do.
func repoSettingsState(p *types.Project, saved bool) string {
	if p.CheckerSandbox {
		return loadedOrIgnored(saved)
	}
	choice := "ignore"
	if saved {
		choice = "load"
	}
	return fmt.Sprintf("loaded in the allowed directories, as the sandbox is off (saved: %s)", choice)
}

func loadedOrIgnored(load bool) string {
	if load {
		return "loaded"
	}
	return "ignored"
}

func init() {
	projectCmd.AddCommand(projectSandboxCmd, projectDockerSocketCmd)
	projectSandboxCmd.AddCommand(projectSandboxShowCmd, sandboxSwitchCmd(true), sandboxSwitchCmd(false),
		projectSandboxRepoCmd, projectSandboxAddCmd, projectSandboxRmCmd)

	for _, cmd := range []*cobra.Command{projectSandboxAddCmd, projectSandboxRmCmd} {
		cmd.Flags().StringArray("read", nil, "file or directory checkers may read without asking (repeatable)")
		cmd.Flags().StringArray("write", nil, "directory checkers may write (repeatable)")
		cmd.Flags().StringArray("host", nil, "network host checkers may reach (repeatable)")
	}
	projectSandboxAddCmd.Flags().StringArray("env", nil, "variable to set, as NAME=VALUE (repeatable)")
	projectSandboxRmCmd.Flags().StringArray("env", nil, "variable to unset, by name (repeatable)")
}
