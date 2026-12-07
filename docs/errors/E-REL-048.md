# E-REL-048: no room for more addresses

Your own cloud takes at most 24 custom addresses, and they are taken, so address `<host>` does not fit. In your own cloud, the load balancer holds certificates for at most 24 custom addresses, shared by the `domains` of every app of the organisation, previews' addresses included. An address that an app no longer lists counts until its certificate is deleted, a few minutes after the release that removed it. The platform checks the room when a release starts, so a publish passes and its release is refused; the version that runs now keeps running. The console shows how many addresses are left. Hosted by us has no such limit. See [Your domain](../guides/permission-list.md).

**Fix:** remove addresses that apps no longer use, then release again
