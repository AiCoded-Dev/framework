# E-GEN-058: robots.txt or favicon.ico cannot be served

The app serves `pages/robots.txt` at `/robots.txt` and `pages/favicon.ico` at `/favicon.ico`, as
they are. `aicoded generate` copies each into the app and refuses one that is a folder or a link to
anything but a file inside `pages/`, a `robots.txt` that is not UTF-8 text or is larger than
500 KiB, and a `favicon.ico` that does not start as an ICO file or is larger than 1 MiB. A PNG file
named `favicon.ico` is not an ICO file: convert it.

**Fix:** keep `pages/robots.txt` a UTF-8 text file of at most 500 KiB and `pages/favicon.ico` an ICO
file of at most 1 MiB, each a file inside `pages/`
