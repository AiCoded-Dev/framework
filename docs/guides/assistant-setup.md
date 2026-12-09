# Connect your AI assistant

Your AI assistant needs one thing added: the aicoded.cloud MCP, at
`https://api.aicoded.cloud/mcp`. This page gives the command or the configuration for Claude
Code, the Claude desktop app, Codex and Cursor, says what the sign-in asks of you, and lists what
your computer needs.
From then on the assistant installs the `aicoded` CLI itself, signs it in, and builds your apps
with it.

## What your computer needs

- Go 1.26 or later, with `go` on `PATH`, and Go's bin folder, `$(go env GOPATH)/bin`, on `PATH`
  too, so that the `aicoded` that `go install` puts there is found.
- Chrome, to open and check in a browser the apps that `aicoded dev` runs. Firefox should work
  but is not tested. Safari does not work: it drops the persona cookie on plain http, and macOS
  does not resolve `*.localhost`.
- git 2.31 or later, to publish (E-PUB-012).
- A MySQL 8 server on your computer, once an app keeps data in its SQL database; see
  [aicoded dev](dev.md).

You do not install `aicoded` yourself: the assistant installs the exact version that the platform
names, with `go install`.

## Claude Code

```sh
claude mcp add --transport http aicoded https://api.aicoded.cloud/mcp
```

The server is then available in the folder you ran the command in; add `--scope user` after
`add` to have it in every folder. In Claude Code, `/mcp` shows the server and starts its sign-in.

## Claude desktop app

On the Plugins page, choose Add, add a custom connector named `Aicoded MCP` with the URL
`https://api.aicoded.cloud/mcp`, and connect it: the sign-in opens in your browser. The Code tab
then has the server, next to its shell.

The connector belongs to your Claude account: Claude's servers keep its sign-in, and it appears in
your Claude chats on the web and on your phone too, where with no shell only the MCP's tools
work. See [the aicoded.cloud MCP](remote-mcp.md).

## Codex

Add to `~/.codex/config.toml`:

```toml
[mcp_servers.aicoded]
url = "https://api.aicoded.cloud/mcp"
```

## Cursor

Add to `~/.cursor/mcp.json`, next to any servers it lists already:

```json
{
  "mcpServers": {
    "aicoded": {
      "url": "https://api.aicoded.cloud/mcp"
    }
  }
}
```

## Signing in

When the assistant first connects, it opens the sign-in page in your browser.

1. Choose how you sign in: Google, Microsoft, or "Your company's SSO" with your organisation's
   name on the platform. In an organisation that invited you, sign in with Google, with the
   account you were invited with. A new builder of an organisation on Microsoft Entra signs in
   once through "Your company's SSO"; after that the Microsoft button works too.
2. The consent page is always shown, even when your browser was signed in already. It names the
   assistant, how the platform knows that name, the email you are signed in as, and the address
   the sign-in returns to, on your computer or the assistant's own. A name that only the assistant itself gave is marked "unverified". It then says
   what the assistant may do: act as you in every organisation where you are a builder, listing
   them, to build and publish apps, ask for their release, read their logs, and sign in your
   `aicoded` CLI. Check the name and the address, then choose Allow, or Deny.
3. The browser returns to the assistant, which is now signed in.

When you are not a builder in any organisation, the sign-in page says so: ask your administrator
to add you to your organisation's builder group, or to invite you.

The assistant keeps its sign-in and renews it by itself. It signs in again when you have not used
it for 30 days, or when you are no longer a builder in any organisation. An assistant that has not
used the server for 30 days is forgotten, and so are the `aicoded` sign-ins it made.

## What happens next

The assistant reads the server's instructions and calls `orgs`. With several organisations it
asks you which one to use. For a new app it installs `aicoded`, signs it in with a one-time code,
and runs `aicoded init`; it then checks, runs and publishes the app with the CLI in its shell.
[The aicoded.cloud MCP](remote-mcp.md) lists its tools and the steps.

## Without an assistant

Install `aicoded` with `go install aicoded.dev/framework/cmd/aicoded@latest`, sign in with
`aicoded login --org <organisation>` in a browser, and use the commands that
[the tools](tools.md) list.

## See also

- [The aicoded.cloud MCP](remote-mcp.md): its tools, the organisations and the CLI's sign-in.
- [Quick start](quickstart.md): create and run an app by hand.
- [Tools](tools.md): the `aicoded` commands.
