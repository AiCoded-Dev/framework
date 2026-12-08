# E-MCP-001: You have no access to an organisation with that name

A tool of the aicoded.cloud MCP acts in the organisation its `org` argument names, by the slug
that `orgs` lists. You are not a builder in an organisation with that slug: it does not exist,
or you are not in its builder group, your invitation ended, or your company login no longer lets
you in. The message is the same in each case. Access is checked again at least every 15 minutes,
so a change your administrator made shows up within that time.

**Fix:** call `orgs` and use a slug it lists; ask your administrator if yours is missing.
