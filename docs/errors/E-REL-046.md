# E-REL-046: the address is not under your organisation's domain

Address `<host>` is not under a domain your organisation verified, or its domain lost its TXT record; a commit that lists it cannot be published. An address in `domains` of the permission list is a name under a domain that an admin of the organisation added on the console's Domains page, and that the platform found the TXT record of, at `_aicoded.<domain>`. The platform checks each address when it decides on a publish, at the end of the delivery pipeline, and again when a release starts: the publish fails with this problem in its step `decision`, and a release or a request for the release of a held publish is refused the same way. The version that runs now keeps running. An address already live under a domain that lost its TXT record keeps serving, and a release that keeps it passes; only a new address under that domain is refused, until an admin verifies the domain again. See [Your domain](../guides/permission-list.md).

```yaml
domains:
  production: [rooms.acme.example]   # refused until an admin verified acme.example
```

**Fix:** ask an admin to add or re-verify the domain on the console's Domains page, or remove the address from `domains`
