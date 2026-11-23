# E-MAN-011: file store not declared

The app opened a file store that its permission list (`aicoded.yaml`) does not declare. Every store is declared under `data`, so security sees where the app keeps files.

**Fix:** add `- source: filestore:<name>` to `data` in `aicoded.yaml`.
