---
sidebar_position: 5
---

# Monitor groups

A group holds monitors and other groups, such as "Production" with "Website" and "Databases" inside it. A monitor is in one group or in none. For labels that overlap, use tags: a monitor can have several. Groups are available from 0.3.0.

The monitor list shows the groups first and then the ungrouped monitors. Click a group to collapse or open it, and your browser remembers which are open. While you search or filter, the list is flat.

## Create and arrange groups

Press **Edit groups** above the monitor list. Until you press **Done**, you can:

- create a group with **New group**, or **New group inside** in a group's menu
- drag monitors and groups to reorder them, and into and out of groups. With the keyboard, press Space or Enter on an item's handle, move it with the up and down arrow keys, and press Space or Enter to drop it
- rename, move, pause, resume and delete a group from its menu

You can also choose a monitor's **Group** in its form.

Deleting a group keeps what is in it: its monitors and inner groups move up one level.

## Status

A group shows the worst status among its running monitors, those of its inner groups included: Down, then Pending, then Maintenance, then Up. Paused monitors don't count, and a group in which nothing runs has no status.

A group sends no notifications. Its monitors do, through their own channels.

## Pause a group

**Pause all** pauses every monitor in the group and its inner groups, and **Resume all** resumes them. Two things to know:

- The pause is set on each monitor. **Resume all** also resumes monitors that you had paused one by one, and a monitor you add to the group later isn't paused with it: it stays paused or running as it was.
- When the workspace has a limit of active monitors, a resume that would pass it is refused and changes nothing.

## Maintenance windows and status pages

The forms of maintenance windows and status pages have **Add a group's monitors**, and **Add every monitor with a tag** does the same for a tag. A status page can also take a group as a [section](./status-pages.md#sections).

Each adds the monitors that are there at that moment. A monitor you put in the group or tag later isn't added by itself.

## API

| Request | What it does |
|---|---|
| `GET /api/v1/monitor-groups` | Lists the groups, with their status and monitor counts |
| `POST /api/v1/monitor-groups` | Creates a group from `name` and an optional `parent_id` |
| `GET`, `PATCH`, `DELETE /api/v1/monitor-groups/{id}` | Reads, changes or deletes one |
| `POST /api/v1/monitor-groups/{id}/move` | Puts it in `parent_id` (empty for the top level), next to `before_id` or `after_id` |
| `POST /api/v1/monitor-groups/{id}/pause` and `/resume` | Pauses or resumes every monitor in it |
| `POST /api/v1/monitors/{id}/move` | Puts a monitor in `group_id` (empty for none), next to `before_id` or `after_id` |
| `GET /api/v1/monitors?group_id={id}` | Lists the monitors directly in a group, or with `none` the ungrouped ones |

A monitor has its group in `group_id`, which you can also send when you create or update it.
