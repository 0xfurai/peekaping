import { expect, it } from "vitest";
import type { ChannelEvents } from "@/app/notification-channels/channel-payload";
import en from "./locales/en-US.json";

type Labels = Record<ChannelEvents[number] | "limit" | "required", string>;
const english: Labels = en.notifications.events;
const locales = import.meta.glob<{ notifications: { events: Labels } }>("./locales/*.json", {
  eager: true,
  import: "default",
});

it.each(Object.entries(locales))("names the channel events in %s", (_, locale) => {
  const labels = locale.notifications.events;
  expect(Object.keys(labels).sort()).toEqual(Object.keys(english).sort());
  for (const label of Object.values(labels)) expect(label.trim()).not.toBe("");
});
