# E-MCP-005: Not an app name

`app_create` takes the name of the new app, which becomes the `app:` line of its permission list
and part of its address. A name has 2 to 63 characters: lower-case letters, digits and `-`; it
starts with a letter and does not end with `-`. Nothing was created.

**Fix:** use 2 to 63 lower-case letters, digits and -, starting with a letter and not ending with -.
