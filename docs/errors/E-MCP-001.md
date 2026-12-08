# E-MCP-001: You have no access to an organisation with that name

A tool of the aicoded.cloud MCP acts in the organisation its `org` argument names, by the slug
that `orgs` lists. You are not a builder in an organisation with that slug: it does not exist,
or you are not in its builder group, your invitation ended, or your company login no longer lets
you in. The message is the same in each case.

The platform decides again where you are a builder each time your assistant renews its sign-in,
at least every 15 minutes, and `cli_login` decides again at once. Where it can ask your company
login itself, as for a Google Workspace or Microsoft Entra organisation, a change your
administrator made, such as adding you to the builder group, shows up within that time. A new
builder of a Microsoft Entra organisation signs the assistant in once through "Your company's
SSO" and the organisation's name: the Microsoft button finds only builders who did so before. An
organisation whose company login is another sign-in provider tells the platform your groups only
when you sign in through it: after a change there, sign your assistant in to the aicoded.cloud
MCP again with "Your company's SSO" and that organisation's name. A new invitation counts at a
renewal within 12 hours of your last sign-in with Google, and otherwise once you sign your
assistant in again with Google, with the account you were invited with.

**Fix:** call `orgs` and use a slug it lists; ask your administrator if yours is missing.
