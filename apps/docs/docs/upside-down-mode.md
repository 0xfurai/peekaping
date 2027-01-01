---
sidebar_position: 5
---

# Upside-down mode

An upside-down monitor turns the result of its checks around: a check that fails counts as Up, and one that passes counts as Down. Use it for something that should *not* answer:

- a port that must stay closed to the internet
- an old server or page that should be gone
- a test environment that should be off

Turn on **Upside-down mode** in the monitor form, or send `"upside_down": true` to the API. Any monitor type can use it except a [manual monitor](./manual-monitor.md), which always has the status you set.

## What it changes

- **Retries and notifications** follow the turned-around status. With max retries 2, two checks that pass are Pending and the third takes the monitor Down.
- **Messages** say what the check found, followed by "(upside down)", such as `200 - OK (upside down)` for a monitor that is Down.
- **Response time** is 0 while the monitor is Up, since its check failed.
- **[Slow response alerts](./slow-response-alerts.md)** can't be used with it. The form turns them off, and the API answers 400 when a monitor would have both.
- **Maintenance windows** work as for any other monitor.

:::note
Every failed check counts as Up, whatever made it fail. A typo in the address looks the same as a port that is closed. Create the monitor against something that answers first and see it go Down, then set the real target.
:::

## Push monitors

An upside-down push monitor waits for bad news. Call its push URL when something goes wrong, and the monitor goes Down:

```bash
curl "https://peekaping.example.com/api/v1/push/<token>?msg=disk%20full"
```

The notification carries your message. When a check interval passes without a push, the monitor is Up again. Keep max retries at 0, so that one push is enough to notify you.

A push with `status=down` is turned around too, and counts as Up.

## Remote probes

A probe sends what its check found, and the server turns it around, so probes that you haven't upgraded work too. An older probe only doesn't know when to use the retry interval: it uses it after a check that failed instead of one that passed.
