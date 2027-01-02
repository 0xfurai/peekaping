# Choose which events a channel receives

An active notification channel receives every event sent to it by default. To send only outage alerts to a pager, open the channel, turn on **Send only selected events**, select **Monitor down** and save. Leave the team chat channel on the default setting to send recoveries and other alerts there as well.

The choice applies wherever that channel is used, including on probes. It also applies to repeated Down notifications. Selecting an event doesn't turn on a check or an alert on a monitor. The **Test** button still sends a test message regardless of the selection.

Turn off **Send only selected events** to receive all events again, including new kinds of events added later. To pause deliveries on the entire channel, send `PATCH /api/v1/notification-channels/{id}` with `{"active": false}`. Send `{"active": true}` to resume with the same selection.

**Monitor Down** and **Monitor Up** follow the status shown on the monitor. If you invert the monitor's status, a successful check produces Down and a failed check produces Up.

## Set the events with the API

Pass `events` alongside the channel's `config`. For example, `PATCH /api/v1/notification-channels/{id}` with this body selects outages and certificate expiry alerts.

```json
{
  "events": ["down", "certificate_expiry"]
}
```

| Event | Value |
| --- | --- |
| Monitor goes Down or comes back Up | `down`, `up` |
| Certificate or domain expiry | `certificate_expiry`, `domain_expiry` |
| Peekaping stops checking a monitor or starts checking it again | `monitor_stale`, `monitor_stale_recovered` |
| Response slows down or returns to normal | `slow_response`, `slow_response_recovered` |
| Probe goes offline or comes back online | `probe_offline`, `probe_online` |

Each value may occur once. Omitting `events` when creating a channel selects all events. Omitting it on `PUT` or `PATCH` keeps the current selection. Send `{"events": []}` to reset the channel to all events.
