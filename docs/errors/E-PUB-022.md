# E-PUB-022: a time range the platform keeps no health or usage for

`aicoded health` and the `health` tool of the aicoded.cloud MCP, from `--since` to `--until`, and
the console's Health and Usage tabs and the builder API's `/v1/apps/<app>/health`, from `from` to `to`,
read an app's health and usage over a time range. The platform keeps:

- health by the minute for 14 days, read so for a range of a day at most, and by the hour for 90
  days, read so for a longer or older range;
- usage by the day for 13 months.

This range is not one of them: it starts more than 90 days ago for health or 13 months ago for
usage, it is empty, it ends before it starts, or it starts in the future. The platform read
nothing.

**Fix:** ask for a time within the last 90 days that starts before it ends and before now: move --since and --until; for usage in the console, a time within the last 13 months.
