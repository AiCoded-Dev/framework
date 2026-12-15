# E-RUN-022: a limit of an app with public pages reached

An app with public pages is open to anyone on the internet, so the runner bounds the traffic of
its public pages and the work the app does, with the limits of the app's type. The built-in
"Public site" type has these; a security admin may store a version of the type with others:

| Limit | Name | Public site |
|---|---|---|
| requests to public pages per minute, per visitor | `requests_per_minute` | 120 |
| form posts to public pages per minute, per visitor | `posts_per_minute` | 10 |
| form posts to public pages per hour, for the whole app | `posts_per_hour` | 1000 |
| size of a request body on a public page | `body_bytes` | 1 MiB |
| live connections at once, per visitor | `live_connections` | 4 |
| live messages a visitor sends per minute | `live_frames_per_minute` | 60 |
| mails per hour, for the whole app | `mails_per_hour` | 500 (see E-MAIL-015) |
| calls to outside services per hour, for the whole app | `outbound_per_hour` | 1000 |
| file writes per hour, for the whole app | `file_writes_per_hour` | 200 |
| bytes written to files per hour, for the whole app | `file_bytes_per_hour` | 500 MiB |
| size of one file | `object_bytes` | 10 MiB |

In an app with public pages, a request for a path that matches no page counts as one to a public
page.

A visitor is counted by their address: an IPv4 address, or the /64 of an IPv6 one. A visitor's
minute starts at their first request; the app's hour is an hour of the clock. A visitor over a
limit sees "Too many requests", with status 429, the limit's name and a `Retry-After` header that
says when they may try again; a request body over the limit gets status 413; a live connection
whose visitor sends more messages than the limit closes. A visitor sees nothing more about the app.

Once the app's form posts for the hour reach `posts_per_hour`, every visitor's form post is refused
until the hour turns: one visitor who sends many posts can close the app's public forms for everyone
for the rest of the hour. That is intended: it bounds what anyone can make the app store or send.

The limits of the app's work apply to everything the app does while it has public pages, also on
its pages for staff, since the runner cannot tell work a visitor started from work of the staff. A
call to an outside service, or a write to a file store, over its limit fails in the app with this
code; a file over `object_bytes` is not written. Each limit is counted by each server's runner: an
app that runs on several servers in your own cloud gets up to that many times as much. Previews have
no limits.

The first time in an hour that the app reaches a limit, its owner sees a notice on the app's page in
the console. A runner that has not heard from the platform since it started refuses the app's
calls to outside services and file writes, as it does not know the limits yet.

See [publishing](../guides/publishing.md) and [the request pipeline](../guides/request-pipeline.md).

**Fix:** as a visitor, wait and try again; as the app's owner, make the app do less per visitor or per hour, or ask your security admin for an app type with higher limits
