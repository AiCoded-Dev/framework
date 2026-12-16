# E-WEB-011: the app's error page failed

A page ended with an error, and the app's own error page in `errorpage/` could not show it: its
`Data` returned an error, `web.Redirect` or `web.Download`, `Data` or the template panicked, the
template failed, or both took longer than 2 seconds. The visitor gets the framework's built-in error
page with the status of the first error. The log line says why in `reason`, or in `value` and `stack`
for a panic, with the text of the error only under `aicoded dev` in environment `dev`.

**Fix:** make `Data` in `errorpage/dataprovider.go` return nil within 2 seconds, and keep what can
fail out of `errorpage/index.html`. `Data` reads only the error, the request, the viewer and
constants of the app (E-LINT-015): when a value is missing, such as a header that the browser did not
send, leave it empty and return nil. Work that ignores the `ctx` of `Data` goes on after the answer,
once for every request that fails.
