---
sidebar_position: 5
---

# Domain expiry

A domain whose registration runs out takes every service on it down at once. Peekaping can warn you before that happens: a monitor looks up when the domain of its target expires and tells its notification channels.

## Turn it on

Open a monitor's form and tick **Notify before the domain expires** under **Notifications**. It is off by default. In the API it is the monitor's `domain_expiry_notification` field.

The setting is there for the monitor types whose target can be a public name: HTTP(S), HTTP(S) keyword, HTTP(S) JSON query, TCP, ping, DNS, gRPC keyword, SMTP, MQTT, WebSocket and browser. For a DNS monitor the domain is the one of the name it asks for, not of its resolver.

Only the registered domain counts: a monitor of `https://shop.example.co.uk/health` watches `example.co.uk`.

## When you are notified

The monitor's channels get a notification 30, 14, 7 and 1 days before the domain expires, and one more when it has expired. When you turn the setting on for a domain that is already close, you get one notification for the days that are left. After a renewal it starts over.

When several monitors in a workspace are on the same domain, a channel they share gets one notification, which names the monitors.

In PagerDuty, Opsgenie, PagerTree and Grafana OnCall the domain has an incident of its own. A monitor that goes down and comes back up doesn't resolve it: resolve it yourself once you have renewed the domain. The later warnings go to the same incident, and these services may not alert you again for one that is still open or that you have acknowledged.

## The monitor page

The monitor page shows the domain, the days that are left and the date. The first lookup happens within a minute or so of saving the monitor. When there is no date, the page says why:

| Reason | Meaning |
|--------|---------|
| This target has no registered domain | The target is an IP address or a local name such as `localhost` |
| The registry doesn't publish expiry dates over RDAP | The top-level domain has no RDAP server in IANA's list. This is so for some country domains |
| The registry doesn't know this domain | Nobody has registered the domain |
| The registry gives no expiry date | The registry answers, but keeps the date to itself |
| The last lookup failed | The registry didn't answer. The last known date is kept, and the lookup is tried again within the hour |

The API answers the same at `GET /api/v1/monitors/{id}/domain-expiry`.

## How it works

The server asks the domain's registry over [RDAP](https://about.rdap.org/), the successor of WHOIS, once a day for each domain. [IANA's list](https://data.iana.org/rdap/dns.json) says which server to ask. Your registrar isn't involved, and no account or key is needed.

- A lookup is separate from the monitor's checks. It never changes the monitor's status, and it always runs on the server, also for a monitor that runs on [remote probes](./self-hosting/remote-probes.md).
- A paused monitor isn't looked up and sends nothing.
- Some registries, `.com` among them, extend a domain by a year on the day it expires and take that back later if the registrar doesn't pay. For such a domain you get the warnings before the date, but not always the one that it has expired.
- The server needs to reach `data.iana.org` and the registries over HTTPS. Without that, set [`RDAP_BOOTSTRAP_URL`](./architecture/api-server.md#domain-expiry-lookups) to a copy of the list that names servers it can reach.
