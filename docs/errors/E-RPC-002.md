# E-RPC-002: a malformed or misplaced //ssr:access line

A function of `rpc/` says who may call it with one line in its doc comment:
`//ssr:access caller=<app>[,<app>…] [role=<rule>] [apps=true]`. `caller=` is required and
names the calling apps by the `app:` line of their permission list (`aicoded.yaml`). `role=`
allows calls made on behalf of a viewer: the viewer needs one of the roles joined by `|`, such as
`role=editor|admin`, and `role=*` admits any viewer the calling app serves; roles are
lower-case names, and `*` stands alone. `role=public` is refused: `public` is reserved for
pages open to anyone on the internet, and a call always comes from an app on behalf of a viewer
of the company login, or from the app itself; an app with public pages takes no calls at all
([E-RPC-015](E-RPC-015.md)). `role=visitor` is refused too: `visitor` is reserved for visitors'
pages, and a visitor never reaches another app. `apps=true` allows calls the calling app makes as
itself, with no viewer. At least one of `role=` and `apps=true` is required: without `role=`
no call on behalf of a viewer is allowed, and without `apps=true` no call without a viewer.
Attributes are separated by spaces; an unknown or repeated attribute, a value that breaks these
rules and a second `//ssr:access` line are refused. The line has an effect only on an exported
function, so it is refused on a method, an unexported function, a type, a var or a const. A line
written `// ssr:access`, with a space after `//`, is not read as one and is refused too.

**Fix:** write one line such as `//ssr:access caller=shop role=editor|admin` or `//ssr:access caller=shop,reports apps=true`, with no space after `//`, right above an exported function.
