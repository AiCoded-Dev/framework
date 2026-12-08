# E-MCP-003: Too many sign-in codes

`cli_login` gives a one-time code that signs `aicoded` in on your computer. It gives at most 10
codes an hour to one person, and this call went over that limit. A sign-in that `aicoded login`
already keeps on your computer goes on working.

**Fix:** use the sign-in you have; codes are limited to 10 an hour.
