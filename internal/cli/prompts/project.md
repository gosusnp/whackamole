{{if eq (len .) 1}}The whack project key for this directory is `{{index . 0}}`. Use it as projectKey unless the user or the project's instructions give another.
{{else}}This directory is listed for several whack projects: {{range $i, $k := .}}{{if $i}}, {{end}}`{{$k}}`{{end}}. If the user or the project's instructions don't say which, ask before adding a task.
{{end}}