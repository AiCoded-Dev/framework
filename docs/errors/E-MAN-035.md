# E-MAN-035: invalid visitor login

`login` under `visitors` in the permission list (`aicoded.yaml`) says how visitors of the app sign in. It is either the word `aicoded`, the platform's own login, which needs no setup, or a list of outside providers, each once, with the app's own keys. The only provider supported today is `google`. `login` is missing, is another word, is an empty list, or lists `aicoded`, a provider twice or one that is not supported. A single provider is a list too.

```yaml
visitors:
  login: google                    # wrong: a provider outside a list
```

```yaml
visitors:
  login: aicoded                   # or a list: [google]
```

See [the permission list](../guides/permission-list.md).

**Fix:** write `login: aicoded`, or a list of outside providers, each once, such as `login: [google]`
