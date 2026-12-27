# E-MAN-040: contradictory access for visitors

An entry of the `access` section of the permission list (`aicoded.yaml`) says something about visitors that `aicoded generate` never writes. The problem is at the entry's path. An entry takes one of these forms:

```yaml
access:
  "/prices":  {public: true, visitor: optional}                    # a public page that recognises a visitor
  "/account": {visitor: required}                                  # a visitors' page
  "/premium": {visitor: required, visitor_roles: [premium]}        # one for a visitor role
```

`visitor` is only `required` or `optional`. A visitors' page is never public and has no `require`, which holds the roles of employees. Only a public page has `visitor: optional`, and only a visitors' page has `visitor_roles`.

See [the permission list](../guides/permission-list.md).

**Fix:** run `aicoded generate` and do not edit the `access` section by hand
