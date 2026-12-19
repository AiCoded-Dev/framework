# E-GATE-053: a secret in a commit the history no longer holds

This is a note: it does not stop the publish. gitleaks, which the delivery pipeline also runs over the commits of earlier publishes that a rewritten history left out, found a secret, such as a password, an API key, a private key or a token, in one of them. The note is at the file and line of that commit, and the message names gitleaks' rule and the commit, never the secret itself. The history of this publish does not hold the secret, but the platform still keeps the bundle of the earlier publish that does, until an administrator purges it, and anyone who read the secret can still use it. So a real secret must be revoked all the same. When gitleaks took something else for a secret, such as the name of a text, there is nothing to do. The note shows when the publish before this one held the commit, and is gone from the publish after. With more such secrets than the platform can remove from the change record, 64 at most, the publish ends in `error` instead ([E-PUB-011](E-PUB-011.md)): commit again, even with `git commit --allow-empty`, and publish.

```text
E-GATE-019   the publish whose history holds the commit with the key
E-GATE-053   the next publish, of a history rewritten without the key: it passes this check
```

**Fix:** if it is a real secret, ask its owner to revoke it and your administrator to purge the bundles of the earlier publishes that hold it.
