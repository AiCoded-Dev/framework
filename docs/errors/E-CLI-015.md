# E-CLI-015: aicoded cannot keep its open files from the apps

`aicoded dev` starts apps, and `aicoded check` runs their tests, as programs of their own. Those
programs get only the files `aicoded` gives them: before it starts one, `aicoded` lists every file
it has open, also those it inherited from the program that started it, such as your shell or
your AI assistant, and keeps them from the app. It lists them in `/proc/self/fd` on Linux and in
`/dev/fd` on macOS. It could not: `/proc` is not mounted, or the system is neither Linux nor
macOS. `aicoded` then starts nothing, rather than let an app or a test reach a file it should not.

**Fix:** run aicoded on macOS, or on Linux with /proc mounted
