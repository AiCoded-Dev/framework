# E-RUN-021: no client address on a public page

A public page is open to anyone on the internet, so the runner counts each visitor's requests by
their address and needs it on every request to a public page. The gateway, or the load balancer of
an organisation's own cloud, forwards it in an `X-Forwarded-For` header. This request reached the
runner without one, or with one that is not a single address, so the runner showed this page, with
status 403, and passed nothing to the app. A visitor cannot cause this; the gateway or load balancer
in front of the server does.

See [the request pipeline](../guides/request-pipeline.md) and [publishing](../guides/publishing.md).

**Fix:** make the gateway or load balancer in front of the server forward the visitor's address in one X-Forwarded-For header; tell the platform's operator if it does not
