# E-MAIL-015: mail stopped for this app

An app with public pages can send at most its app type's `mails_per_hour` messages an hour, 500 in
the built-in "Public site" type, counted by each server's runner. The message that would go over
the limit is refused with this code, and the runner stops all of the app's mail at once, even when
it cannot reach the platform, and tells the platform: every message the app sends after that is
refused with this code, on every server and after a restart, until the app's owner resumes the
app's mail in the console. Resuming is recorded in the audit log. Nothing was sent.

A runner that has not heard from the platform since it started, or that lost it for 5 minutes,
also refuses an app with public pages its mail until it hears from it again. Apps without public
pages are not affected: their mail follows the usual rules.

See [mail](../guides/mail.md) and [E-RUN-022](E-RUN-022.md) for the other limits.

**Fix:** find out why the app sent so much mail, such as a public form that sends a message per post, fix it, then ask the app's owner to resume its mail in the console
