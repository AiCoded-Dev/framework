# E-MAN-010: SQL database not declared

The app opened its SQL database, but its permission list (`aicoded.yaml`) does not declare it. The database is declared under `data`, so security sees that the app stores data.

**Fix:** add `- source: sqldb` to `data` in `aicoded.yaml`.
