# E-WEB-011: the app's error page failed

A page ended with an error, and the app's own error page in `errorpage/` could not show it: its
`Data` returned an error, `web.Redirect` or `web.Download`, `Data` or the template panicked, the
template failed, or both took longer than 2 seconds. The visitor gets the framework's built-in error
page with the status of the first error. The log line says why in `reason`, or in `value` and `stack`
for a panic, with the text of the error only under `aicoded dev` in environment `dev`.

**Fix:** make `Data` in `errorpage/dataprovider.go` return nil within 2 seconds, and keep what can
fail out of `errorpage/index.html`. When `Data` reads something that may be missing or slow, such as
the database, log a fixed text, such as "error page: no phone number", leave the value empty and
return nil. Log the error itself only when it holds nothing of the request, a file name or other
data from outside the app: see E-LINT-008. Everything `Data` waits for must get its `ctx`: work that
ignores it goes on after the answer, once for every request that fails.
