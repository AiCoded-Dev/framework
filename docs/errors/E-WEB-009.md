# E-WEB-009: download too large

A hook called `web.Download` with more than 32 MiB of data. The framework logs this error and answers
with 500.

**Fix:** offer a smaller file: fewer rows or columns, or several files, such as one per month.
