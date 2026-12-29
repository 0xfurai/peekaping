---
sidebar_position: 5
---

# Manual monitors

A manual monitor checks nothing: it has the status you set. Use it for something Peekaping can't reach, such as a supplier's service or a physical site, when you still want it on your status page and in your notifications. It is available from 0.3.0.

Create a monitor of the type **Manual Monitor** and choose Up or Down. To change it later, press **Up** or **Down** beside **Set status** on the monitor's page. The new status is recorded at once and notifies the monitor's channels like any other change. While the monitor is paused, that waits until you resume it.

It keeps that status until someone changes it, and counts toward the monitor's uptime for as long as it lasts. Down is Down right away, without retries.

## From a script

Send the status in the monitor's `config`, which is a JSON string, with an API key:

```bash
curl -X PATCH "https://peekaping.example.com/api/v1/monitors/<monitor id>" \
  -H "X-API-Key: <api key>" \
  -H "Content-Type: application/json" \
  -d '{"config": "{\"status\": \"down\"}"}'
```

If a script reports the status regularly, a push monitor fits better: it also goes Down when the script stops reporting.

## What it doesn't have

A manual monitor has no retries, timeout, [upside-down mode](./upside-down-mode.md) or [slow response alerts](./slow-response-alerts.md), and it runs on no [remote probe](./self-hosting/remote-probes.md).
