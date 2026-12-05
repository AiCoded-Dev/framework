# E-REL-045: public pages together with what they may not have

The app's permission list has public pages, open to anyone on the internet, together with something an app with public pages may not have: people outside the company in `audience.external`, outside data (a connector in `data`), calls between apps (`services`), or mail to a domain outside the organisation's own in `email.to_domains`. The release is *Not allowed*: the publish fails, with this problem in its step `decision`, and a release or a request for the release of a held publish is refused the same way, whatever its app type and whatever an approver says. The message names each, as `an app with public pages may not send mail outside the organisation's domains: partner.example`. When the source registry also marks a source as data no app may hold, the problem is E-REL-021 and its message names both. See [app types](../guides/app-types.md).

```yaml
audience:
  public: true
email:
  from: shop@acme.example
  to_domains: [partner.example]    # Not allowed with public pages: mail only the organisation's own domains
```

**Fix:** an app with public pages may not be used by people outside the company, read outside data, call other apps or send mail outside the organisation's domains: remove what the message names from aicoded.yaml, or make the pages not public, run aicoded generate, and publish again
