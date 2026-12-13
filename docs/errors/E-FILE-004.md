# E-FILE-004: the pin file `.aicoded/files.json` is not valid

`.aicoded/files.json` lists the app's data files: for each, its store, its name in the store, its size and its sha256. The message names the rule or limit the file breaks: entries sorted by store, then name, and each store and name once; each store declared in `aicoded.yaml`; each name a valid file name in a store (E-FILE-001); each size from 1 byte to 1 GiB; each sha256 64 lower-case hex digits; at most 1000 files and 10 GiB in all; the file at most 256 KiB, with version 1 and no other keys.

**Fix:** pin files with `aicoded files put` and remove them with `aicoded files rm`.
