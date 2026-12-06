# E-ORG-007: the domain still has addresses

Apps `<apps>` list addresses under `<domain>`. An admin of the organisation, on the console's Domains page, or the platform's operator asked to remove a domain while apps of the organisation still serve or reserve addresses under it in their `domains`, and no other domain the organisation verified covers them. Removing the domain would leave those addresses with no owner, so the platform refuses. Nothing changed. The platform's operator may instead remove the domain together with its addresses, which stop serving. See [Your domain](../guides/permission-list.md).

**Fix:** remove those addresses from their permission lists and release them, then remove the domain
