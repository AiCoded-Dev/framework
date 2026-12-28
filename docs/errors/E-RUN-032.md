# E-RUN-032: visitor login closed

Visitors cannot sign in to this site now. A runner lets visitors in only while the platform says
that the app's visitor login is open. It is closed when:

- the platform's operator turned off `login: aicoded` for this app, for example because the site
  misused it. That also signs out every visitor of the app, and they sign in again once it is back
  on. The app's owner sees a notice on the app's page in the console;
- the app has `login: aicoded` and the platform has no client of its own at Google
  ([E-REL-054](E-REL-054.md));
- the app has `login: [google]` and the keys of that client are missing, in production or in the
  preview.

Someone who starts to sign in sees this page. A visitors' page answers with it too, with status 403,
and the request does not reach the app; the live pages of signed-in visitors close. A public page
with `visitor="optional"` opens as for someone who is not signed in. Other public pages and
employees' pages are not affected, and signing out still works. The visitors' accounts and roles
stay.

With `login: aicoded`, aicoded.cloud shows this page as well: to someone who comes there to sign in
to a site whose login is closed, and to someone who was signing in there when the site's public
pages closed. When the operator turns the login off, the sign-ins in progress there end: someone who
was at Google, or was being asked whether the site may receive their name, then gets a page titled
*Sign-in ended* instead, without this code, and sees this page when they start again.

While all of the site's public pages are closed, visitors' pages answer
[E-RUN-019](E-RUN-019.md) instead. See [access](../guides/access.md) and
[the permission list](../guides/permission-list.md).

**Fix:** as a visitor, try again later or write to the site's owner; as the app's owner, look at the app's page in the console: ask the platform's operator to turn the login on again, or enter the missing keys on the app's Sign-in page
