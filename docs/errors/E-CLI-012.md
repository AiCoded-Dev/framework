# E-CLI-012: The local MCP is gone

`aicoded mcp` served an MCP server for one folder over standard input and output. It is gone: an
AI assistant now connects to the aicoded.cloud MCP, at `https://api.aicoded.cloud/mcp`, or at
`/mcp` of the platform that `AICODED_PLATFORM` names, as the message says. The MCP signs you in
and follows your publishes, and the assistant runs the `aicoded` CLI in its own shell for
everything that needs the files on your computer: `aicoded check`, `aicoded dev --detach`,
`aicoded dev restart <app>`, `aicoded what-broke`, `aicoded describe`, `aicoded mail`,
`aicoded logs --env dev` and `aicoded publish`. Remove the `aicoded mcp` server from your
assistant's configuration.

**Fix:** add the aicoded.cloud MCP to your assistant, as [connect your AI assistant](../guides/assistant-setup.md) shows, and run the `aicoded` commands in its shell.
