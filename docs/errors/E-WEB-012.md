# E-WEB-012: not an address on this site

A hook called `web.AbsURL` with a path that is not a path on this site, or with a request whose host
is not a host name. A path must start with a single `/`, so `//elsewhere.example/` and
`https://elsewhere.example/` are refused, and have no `\`, no control character such as a line
break and no `%` that is not an escape, as in `/50%-off`. The host is the one the request came to,
which the runner and `aicoded dev` forward: a host name with an optional port, such as
`ptdados.casa` or `localhost:8080`. The error names neither the path nor the host.

See [Add search and sharing tags](../tasks/search-and-sharing-tags.md).

**Fix:** pass a path that starts with a single `/`, such as `/en/parishes`, write a `%` in it as
`%25`, and add a query to it only from values your code escaped with `url.QueryEscape`. Call
`web.AbsURL` with the request of the hook it runs in.
