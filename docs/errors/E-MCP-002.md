# E-MCP-002: Too many calls

The aicoded.cloud MCP takes up to 120 tool calls a minute from one person, across every
assistant they use. One sign-in of an assistant also opens at most 10 new sessions a minute, and
keeps at most 20 sessions open at once; an idle session ends after 30 minutes. This call went
over one of those limits and did nothing.

**Fix:** wait a minute, then call again.
