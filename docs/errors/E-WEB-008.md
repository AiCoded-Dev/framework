# E-WEB-008: bad name of a download

A hook called `web.Download` with a name that is not a file name: empty, longer than 255 bytes, not
valid UTF-8, or with a `/`, a `\` or a control character such as a line break. The framework logs
this error, without the name, and answers with 500.

**Fix:** pass 1 to 255 bytes of UTF-8 with no `/`, `\` or control character, such as `report.csv`.
When part of the name comes from data, replace those characters first. The check does not refuse
characters that change the writing direction, such as U+202E, which can make a name look as if it
had another extension, so take the extension from your code and never from what people typed.
