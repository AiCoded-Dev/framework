# E-RUN-033: the provider refused the site's keys

The site signs its visitors in with its own client at an outside provider, `login: [google]` in the
permission list. The visitor came back from the provider, and the provider then refused the client's
id or secret, for example because the secret was mistyped in the console, or was replaced or deleted
at the provider. So nobody can sign in to the site. The visitor sees this page, is not signed in,
and did nothing wrong. Public pages, employees' pages and visitors who are signed in already are not
affected.

The app's owner and the security admins see on the app's *Sign-in* page in the console when the
provider last refused the keys. The keys of the preview and of production are separate, so one may
work while the other does not. New keys need no new publish. An AI assistant never asks for the
secret or takes it in the chat. See [the permission list](../guides/permission-list.md).

**Fix:** as a visitor, try again later or write to the site's owner; as the app's owner or a security admin, enter the client's id and secret again on the app's Sign-in page in the console
