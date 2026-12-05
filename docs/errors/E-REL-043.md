# E-REL-043: public pages that the app type does not allow

The app's permission list has public pages, open to anyone on the internet, and its app type, the one `class` names (the *Internal tool*, `internal-tool`, when it names none), does not allow public pages; nor does a name that is not one of the organisation's app types. Only a type with `public: true`, such as the built-in *Public site* (`public-site`), allows them. A publish whose list has public pages fails when the platform decides on its release; a release, a request for the release of a held publish and a preview are refused the same way, also when a security admin changed the type since the publish, and no approval card overrides it. The message names the type. See [app types](../guides/app-types.md).

```yaml
class: public-site                 # an app type that allows public pages
audience:
  public: true
```

**Fix:** set class: public-site in aicoded.yaml, or the name of another app type that your security admin made to allow public pages, or make the pages not public, run aicoded generate, and publish again
