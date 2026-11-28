# E-PUB-022: a time range the platform keeps no health or usage for

The console's Health and Usage tabs, the platform's fleet health and the builder API's
`/v1/apps/<app>/health` read an app's health and usage over a time range, from `from` to `to`.
The platform keeps:

- health by the minute for 14 days, read so for a range of a day at most, and by the hour for 90
  days, read so for a longer or older range;
- usage by the day for 13 months.

This range is not one of them: it starts more than 90 days ago for health or 13 months ago for
usage, it is empty, it ends before it starts, or it starts in the future. The platform read
nothing.

**Fix:** give a from that is before to and before now, within the last 90 days for health, or the last 13 months for usage.
