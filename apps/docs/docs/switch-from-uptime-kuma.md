---
sidebar_position: 3
description: Move the monitors, groups, notification channels, maintenance windows and status pages of an Uptime Kuma install to Peekaping.
---

# Switch from Uptime Kuma

Peekaping reads the database file of an Uptime Kuma install and adds its setup to a workspace. You see a full list of what comes over, and what doesn't, before anything changes. Uptime Kuma isn't changed, so you can run both side by side until you are sure.

You need:

- Uptime Kuma **2.x** or **3.0** with its default SQLite database. Upgrade a 1.x install to 2.x first. An install on MariaDB has no `kuma.db`, so it can't be imported.
- To be an **owner** of the Peekaping workspace.

## 1. Copy kuma.db

Stop Uptime Kuma first. While it runs, its newest changes are in a second file, `kuma.db-wal`, and a copy of `kuma.db` alone can miss them.

With Docker, for a container named `uptime-kuma`:

```bash
docker stop uptime-kuma
docker cp uptime-kuma:/app/data/kuma.db ./kuma.db
docker start uptime-kuma
```

Without Docker, the file is `data/kuma.db` in the directory you run Uptime Kuma from.

:::warning

`kuma.db` holds the passwords and tokens of your monitors and notification channels. Delete the copy when you are done.

:::

## 2. Look at the preview

In Peekaping, open **Settings**. Under **Import**, choose the file at **Uptime Kuma database (kuma.db)**.

Peekaping reads the file and shows three lists:

- **Comes over**: how many records of each kind. Open a line to see their names. It also says how many open incidents become public with their status page.
- **Doesn't come over**: each record that stays behind, and why. A notification channel is listed with the monitors that used it.
- **Comes over changed**: settings that Peekaping doesn't have, and values it stores differently.

Nothing has changed at this point. The server deletes the uploaded file as soon as it has read it.

## 3. Import

Choose **Import**. Peekaping adds everything in one step: if something fails, nothing is added. The records come in beside the ones already in the workspace, and importing the same file twice adds them twice. If the connection breaks before the answer arrives, look at your monitors before you try again, since the import may have finished.

Active monitors start running at once, so for as long as Uptime Kuma runs too, both of them send alerts. Pause the monitors in one of them, or stop Uptime Kuma when you are happy with the result.

## 4. Update your push monitors

The address of a push monitor changes. Open the imported monitor in Peekaping, copy its push URL, and update the job that calls it:

| | Address |
|---|---|
| Uptime Kuma | `https://kuma.example.com/api/push/<token>` |
| Peekaping | `https://peekaping.example.com/api/v1/push/<token>` |

The parameters `status`, `msg` and `ping` stay the same. The token usually stays too. The imported monitor gets a new one if it had none, if it is longer than 255 characters, or if another monitor in Peekaping already has it, for example after a second import. So check that the monitor receives the next call.

## What comes over

| Uptime Kuma | Peekaping |
|---|---|
| Monitors | Monitors of the same type, with their intervals, retries and settings. A paused monitor stays paused, and one in upside down mode stays in [upside-down mode](upside-down-mode.md). A manual monitor keeps the status it shows, and one without a status comes over paused. One that warns before its [domain expires](./domain-expiry.md) still does |
| Groups | [Monitor groups](monitor-groups.md), nested and in the same order. A monitor in a paused group comes over paused |
| Tags | Tags. A tag with a value becomes a tag of its own, such as `region: eu` |
| Notifications | Notification channels, linked to the same monitors |
| Proxies | Proxies |
| Maintenance | Maintenance windows |
| Status pages | Status pages, with their groups as [sections](status-pages.md#sections), in the same order |
| Incidents of status pages | Incidents with their dates. A red one is critical, a yellow one a warning, and any other information. One that Uptime Kuma no longer shows on the page comes over resolved |
| Data retention and certificate warnings | The workspace's settings, in place of its own. They apply to all of its monitors, so a shorter retention period also deletes the older history of the monitors that were there before |

## What doesn't come over

- The **heartbeat history** and the uptime percentages. Peekaping starts counting on the day you switch.
- **Users and API keys**. Invite people to the workspace, and create new keys.
- Monitors of a type, and notification channels of a provider, that Peekaping doesn't have. The preview names each one.
- The **remote browsers**. Browser monitors come over, and Peekaping opens their pages in the Chromium that `BROWSER_URL` names. Set that up before you import: see [Chromium for browser monitors](./self-hosting/chromium.md).
- The custom CSS of status pages, which is written for the page of Uptime Kuma. See [Custom CSS](./status-pages.md#custom-css) to write your own.

## Small differences

Most differences are in the preview. These aren't:

- The warnings about an expiring domain come 30, 14, 7 and 1 days before, and once it has expired. The days can't be changed. If you chose your own in Uptime Kuma, the preview names them.
- An SMTP monitor without a security setting doesn't try STARTTLS.
- A keyword monitor looks for the keyword in the response as it was sent. Uptime Kuma removes the spaces from a JSON response first.
- Markdown in the description or footer of a status page, or in an incident, is shown as plain text.

## Large files

Most of a `kuma.db` is history, so it can be large. Peekaping takes files of up to 1 GiB. If yours is larger, or the upload fails:

- Set [`KUMA_IMPORT_MAX_MB`](./architecture/api-server.md#environment-variables) on the Peekaping server to a higher limit. It needs as much free space in its temporary directory.
- A reverse proxy in front of Peekaping can have a limit of its own. For nginx it is `client_max_body_size`, and 1 MB by default.
- Or make the file smaller: in Uptime Kuma, under **Settings**, **Monitor History**, clear the statistics and shrink the database. Do this on a copy if you want to keep the history.
