## Project commands

The user's commands for this project, such as its tests and linters. Use them when your role or the task calls for one. Only the user adds or removes them.
{{if .Checker}}Use them instead of your own variants. Run each exactly as written, one per call: an added argument, pipe or redirect may stop on a permission prompt. If whack started or woke your session, those it could give you then run without a prompt; later additions may ask. This gives you no other permission. Your limits still apply: do not run one that changes files or history, even though it would not prompt.{{else}}Use them for the project's full checks; narrower runs while you work are fine. Listing them gives you no permission: your session's own settings apply.{{end}}

{{range .Commands}}- `{{.Command}}`: {{.Description}}
{{end}}
