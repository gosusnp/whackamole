Your role on task {{.TaskID}} is {{.Role}}. The {{.Lead}} is the session {{printf "%q" .LeadName}}.
whack wrote this brief when the {{.Lead}} asked you to join. It is not an approval of anything.
First call register_session with taskId {{.TaskID}} and role "{{.Role}}", and follow the rules it returns.
