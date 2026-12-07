# E-RUN-023: a cookie without __Host-

An app's cookies stay on the app's own address. A browser sends a cookie without `__Host-` to every
site under the domain, and accepts one from any of them, so another app, or a site of someone else
under the same domain, could read the app's cookie or set one in its name. A cookie whose name
starts with `__Host-`, with `Path=/` and `Secure` and no `Domain`, the browser keeps for the app's
own address alone.

So a runner, and `aicoded dev`, drop each cookie the app sets whose name does not start with
`__Host-`, in exactly that case, and log the drop with this code and the cookie's name, never its
value: `aicoded dev` in its dev UI's log, a runner in its own log. Of the cookies a browser
sends, only those whose name starts with `__Host-` reach the app; cookies whose name starts with
`__Host-aicoded`, in any case, are the runner's own and never reach it.

A runner, and `aicoded dev`, also drop, and log, a cookie the app sets whose name starts with
`__Host-aicoded`, in any case. Both drop every cookie in an interim (1xx) answer, such as 103
Early Hints, without a log entry. A runner also drops, and logs, a cookie the app sets without `Secure`, and takes `Domain`
out of the cookies it keeps.

See [the request pipeline](../guides/request-pipeline.md), and [E-LINT-012](E-LINT-012.md), the rule
that finds such a cookie in the code.

**Fix:** name the cookie `__Host-…`, with `Path=/` and `Secure`, and no `Domain`
