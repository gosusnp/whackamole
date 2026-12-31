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
const sandboxAppliesNext = "This applies to checkers started or woken from now on. " +
	"Running checkers keep their old sandbox settings until stopped and woken."

var projectSandboxCmd = &cobra.Command{
	Use:   "sandbox",
	Short: "Confine the commands of a project's checkers",
	Long: `Choose how Claude Code's sandbox confines a project's checkers. It is on by
default. Their commands can write in their working directory and temporary
directories, and reach no network host but this machine's own. Your own Claude
Code settings also apply, and can allow more. It limits mistakes and hostile
code, but is not a security boundary.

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
			if p.CheckerSandbox {
				fmt.Fprintf(out, "Repository settings: %s\n", loadedOrIgnored(p.CheckerRepoSettings))
			} else {
				fmt.Fprintln(out, "Repository settings: loaded, as the sandbox is off")
			}
			if p.CheckerSandbox && p.CheckerDockerSocket {
				if _, err := findDockerSocket(); err != nil {
					fmt.Fprintf(out, "Docker socket: not available: %v\n", err)
				} else {
					fmt.Fprintln(out, "Docker socket: allowed")
				}
			}
			if entries.Empty() {
				fmt.Fprintln(out, "Added: nothing")
			}
			printSandboxEntries(out, entries)
			noteReadPathsInert(out, p, entries)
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
			fmt.Fprintln(out, "Blocked from reading, unless the checkout is inside or a read path names it:")
			if !p.CheckerSandbox {
				fmt.Fprintln(out, "With the sandbox off, code run by project commands can still read these.")
			}
			for _, name := range db.CredentialPaths {
				fmt.Fprintf(out, "  ~/%s\n", name)
			}
			fmt.Fprintf(out, "Also blocked: %s under ~ or the checkout (commands can read %s).\n",
				strings.Join(db.EnvFiles, ", "), envExample)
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
					fmt.Fprintln(out, "Checkers now run project commands unsandboxed, with whatever code is there.")
					entries, _, err := db.NewSandboxStore(database).List(p.ID)
					if err != nil {
						return err
					}
					noteReadPathsInert(out, p, entries)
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
			fmt.Fprintf(out, "Repository settings for %s checkers: %s\n", p.Key, loadedOrIgnored(load))
			if load {
				fmt.Fprintln(out, "A repository can now get around the sandbox. Do this only for code you trust.")
			}
			fmt.Fprintln(out, sandboxAppliesNext)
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
or woken afterwards.`,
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
				return nil
			}
			warnDockerSocket(out, p)
			noteDockerSocket(out, p)
			fmt.Fprintln(out, sandboxAppliesNext)
			return noteNoSandboxDirectory(out, database, p)
		})
	},
}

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

// noteDockerSocket says why the socket, turned on, has no effect.
func noteDockerSocket(out io.Writer, p *types.Project) {
	if !p.CheckerSandbox {
		fmt.Fprintln(out, "No effect while the sandbox is off, which already lets checkers' commands reach Docker.")
	} else if _, err := findDockerSocket(); err != nil {
		fmt.Fprintf(out, "Checkers get no Docker access: %v\n", err)
	}
}

var projectSandboxAddCmd = &cobra.Command{
	Use:   "add <key>",
	Short: "Let sandboxed checkers read a path, write a directory, reach a host or get a variable",
	Long: `Add to what a project's sandboxed checkers can do.

Checkers read a read path, a file or directory, without asking. It does nothing
while the sandbox is off, and does not limit what else they can read. Their Read
tool can then also read files there that your own sandbox denyRead protects.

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
			noteReadPathsInert(out, p, added)
			printSandboxWarnings(out, db.SandboxWarnings(added, getDBPath(cmd)))
			fmt.Fprintln(out, sandboxAppliesNext)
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
			fmt.Fprintln(out, sandboxAppliesNext)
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

// noteReadPathsInert says that read paths do nothing while the sandbox is off.
func noteReadPathsInert(out io.Writer, p *types.Project, e types.SandboxEntries) {
	if !p.CheckerSandbox && len(e.ReadPaths) > 0 {
		fmt.Fprintln(out, "Read paths do nothing, and lift no block, while the sandbox is off.")
	}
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
