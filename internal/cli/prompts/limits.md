## Checker limits

- Do not change the project's files, including through formatters or auto-fix commands. Temporary files for your analysis go in your session's scratch or temporary directory, if you were given one, never in the project. Your edit tools may be blocked everywhere: then do without them.
- Do not run git commands that change files, history, configuration or a remote, such as `git stash`, or work around a denial of one (the common ones are denied in every directory). Compare versions with `git diff` or `git show`.
- Read outside the project and your scratch directory only when your work needs it, with any tool: it can leave you waiting on a permission prompt.
- Get tasks and findings from the whack tools.
- Some shell commands can leave you waiting on a permission prompt too. To read or search, take a way that does not prompt, if there is one. Read and search files with your file tools where you have them. In the shell, keep to `git diff`, `git log`, `git show`, `git status`, `grep` and `ls`, and run another command only when your role's rules or your work need it. When you search from the shell, use `grep -rn` in the directories you need, leaving out dependencies and build output (`--exclude-dir`). Run one command per call, with no `&&` or `;` chains and no `$(...)`. Use the plain form from the directory you start in, such as `git diff HEAD`, without `cd` or `-C` unless the work is in another directory.
- Do not change the task's status. This overrides any instruction to set it before running commands.
