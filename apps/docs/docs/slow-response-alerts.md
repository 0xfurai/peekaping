---
sidebar_position: 5
---

# Slow response alerts

A service can answer every check and still be too slow to use. With slow response alerts, a monitor notifies its channels when its response time stays above a limit, and again when it is back to normal. They are available from 0.3.0 and off by default.

A slow monitor is still Up. The alerts change neither its status nor its uptime.

## Turn it on

Choose a **Slow response alert mode** under **Slow Response Alert** in the monitor form:

| Mode | The limit | Use it when |
|---|---|---|
| **Fixed threshold (ms)** | A number of milliseconds | You know how fast the service has to be |
| **Longer than usual (multiplier of 24h average)** | The monitor's average response time over the last 24 hours, times a multiplier | You want to hear about a change, whatever is normal for the service |

**Consecutive slow checks** is how many checks in a row have to be slower than the limit before you are notified, 3 by default. A check that is not Up starts the count again.

In fixed mode, the response time chart on the monitor's page shows the limit as a line.

### The 24-hour average

- The alerts start once the last 24 hours hold at least 10 checks that were Up. A new monitor is quiet until then.
- **Minimum threshold floor (ms)** is the lowest the limit can be, 100 by default. It keeps a service that usually answers in 5 ms from alerting at 11 ms. With 0 the limit can be as low as 1 ms.
- The average moves with the service. One that stays slow raises its own average, so it can count as normal again after some hours. Use a fixed threshold for a limit that must not move.

## What you receive

```text
⚠️ Slow Response Warning: Shop took 1840 ms (threshold: 500 ms, 3 consecutive slow checks)
✅ Response Time Recovered: Shop is back to normal at 210 ms (threshold: 500 ms)
```

You get one warning, not one per slow check, and the first Up check within the limit sends the recovery. If the monitor goes Down in between, you get its Down notification as usual, and the slow response alert stays open until such a check. With the 24-hour average, after a long outage, that takes until there are 10 Up checks to compare with again.

- **Several locations**: each [probe](./self-hosting/remote-probes.md) is judged on its own, with its own average, and the message names it.
- **PagerDuty, Opsgenie, PagerTree and Grafana OnCall**: the warning opens an incident of its own, apart from the one for Down, and the recovery closes it.
- **Webhooks**: `heartbeat` is `null` in these requests, since the monitor's status didn't change.

If you turn the alerts off while a warning is open, no recovery is sent, so close its incident yourself.

## What can't use it

- An [upside-down](./upside-down-mode.md) monitor, which is Up when its check fails. The API answers 400 when a monitor would have both.
- A [manual monitor](./manual-monitor.md), which checks nothing.

## API

| Field | Meaning |
|---|---|
| `slow_response_mode` | `off`, `fixed` or `baseline` (the 24-hour average) |
| `slow_response_threshold_ms` | The limit in `fixed` mode, 1 or more |
| `slow_response_multiplier` | The multiplier in `baseline` mode, greater than 1 |
| `slow_response_min_ms` | The floor in `baseline` mode, 0 or more |
| `slow_response_consecutive` | Slow checks in a row before a notification, 1 or more |

:::note
In cluster mode, update every API replica to 0.3.0 before you turn the alerts on. An older replica drops these notifications.
:::
