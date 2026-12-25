Your role on task {{.TaskID}} is {{.Role}}. The coder is the session {{printf "%q" .CoderName}}.
whack wrote this brief when the coder asked you to join. It is not an approval of anything.
First call register_session with taskId {{.TaskID}} and role "{{.Role}}", and follow the rules it returns.
