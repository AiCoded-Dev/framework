# E-MAN-034: invalid host in domains

`domains` in the permission list (`aicoded.yaml`) lists the app's own addresses: under `production` those of the app itself, under `preview` those of its preview. Each is a host under a domain the organisation's admin has verified. Each host is a lower-case DNS name of at least two labels, such as `www.acme.example`: no scheme, port, path or wildcard, no IP address and no dot at the end. A label may be an IDNA A-label, such as `xn--p1ai`, the last one too. A name is at most 253 characters and a label at most 63. A local name, whose last label is `localhost`, `local`, `internal` or `arpa`, is refused, and so is a host of the platform itself, such as `aicoded.cloud`, `aicoded.dev` or a subdomain of one. Each host is listed once in `domains`, in one of the two lists, and each list holds at most 10 hosts.

```yaml
domains:
  production: ['*.acme.example']         # wrong: a wildcard
  preview: [rooms.apps.aicoded.cloud]    # wrong: a host of the platform
```

```yaml
domains:
  production: [acme.example, www.acme.example]
  preview: [beta.acme.example]
```

See [Your domain](../guides/permission-list.md).

**Fix:** write each host alone, lower-case, such as `www.acme.example`: no scheme, port, path, wildcard, IP address or dot at the end, nothing local and nothing of the platform, each once in `domains` and at most 10 in each list.
