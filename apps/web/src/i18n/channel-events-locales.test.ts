import { expect, it } from "vitest";
import type { ChannelEvents } from "@/app/notification-channels/channel-payload";
import en from "./locales/en-US.json";

type Status = "down" | "up";
type Labels = Record<Exclude<ChannelEvents[number], Status> | "monitor_status" | "limit" | "required", string>;
const english: Labels = en.notifications.events;
type Locale = { notifications: { events: Labels }; monitors: { view: { status: Record<Status, string> } } };
const locales = import.meta.glob<Locale>("./locales/*.json", {
  eager: true,
  import: "default",
});

it.each(Object.entries(locales))("names the channel events in %s", (_, locale) => {
  const labels = locale.notifications.events;
  expect(labels.monitor_status).toContain("{{status}}");
  const { up, down } = locale.monitors.view.status;
  expect(up.trim()).not.toBe("");
  expect(down.trim()).not.toBe("");
  expect(up).not.toBe(down);
  expect(Object.keys(labels).sort()).toEqual(Object.keys(english).sort());
  for (const label of Object.values(labels)) expect(label.trim()).not.toBe("");
});
