import { describe, expect, it } from "vitest";
import { AxiosError, AxiosHeaders, type AxiosResponse } from "axios";
import type { WorkspaceportChange } from "@/api/types.gen";
import en from "@/i18n/locales/en-US.json";
import { isDatabase, kumaErrorMessage, noteLines, outcomeUnknown, settingName } from "./kuma-import";

const t = (key: string, vars: Record<string, unknown> = {}): string => {
  const found = key.split(".").reduce<unknown>((node, part) => (node as Record<string, unknown>)?.[part], en);
  if (typeof found !== "string") return `MISSING ${key}`;
  return found.replace(/\{\{(\w+)\}\}/g, (_, name: string) => String(vars[name] ?? `{{${name}}}`));
};

const refused = (status: number, data: unknown = {}) =>
  new AxiosError("refused", "ERR", undefined, undefined, {
    status, data, statusText: "", headers: {}, config: { headers: new AxiosHeaders() },
  } as AxiosResponse);

describe("isDatabase", () => {
  it("knows an SQLite file by its start", async () => {
    expect(await isDatabase(new Blob(["SQLite format 3\0 and more"]))).toBe(true);
    expect(await isDatabase(new Blob(['{"format":"peekaping-workspace"}']))).toBe(false);
    expect(await isDatabase(new Blob([]))).toBe(false);
  });
});

describe("kumaErrorMessage", () => {
  it.each([
    [refused(400, { error: { code: "NOT_KUMA_DATABASE" } }), "not an Uptime Kuma database"],
    [refused(400, { error: { code: "KUMA_DATABASE_DAMAGED" } }), "is damaged"],
    [refused(400, { error: { code: "KUMA_VERSION_NOT_SUPPORTED" } }), "Uptime Kuma 1.x"],
    [refused(400, { error: { code: "KUMA_SETUP_TOO_LARGE" } }), "too large to import"],
    [refused(413, { message: "request body too large" }), "KUMA_IMPORT_MAX_MB"],
    // A proxy's own answer is not JSON
    [refused(413, "<html>"), "KUMA_IMPORT_MAX_MB"],
    [refused(429), "reading another file"],
    [refused(409, { error: { code: "KUMA_SETTINGS_CHANGED" } }), "changed since the preview"],
    [refused(400, { message: "The upload was cut off" }), "The upload was cut off"],
    [new Error("boom"), "Failed to import the file"],
  ])("words %s", (error, expected) => {
    expect(kumaErrorMessage(error, t)).toContain(expected);
  });
});

describe("outcomeUnknown", () => {
  it("is an import without an answer of the server itself", () => {
    expect([new AxiosError("Network Error"), refused(502), refused(504)].map(outcomeUnknown)).toEqual([true, true, true]);
    expect([refused(400), refused(429), refused(500), new Error("boom")].map(outcomeUnknown)).toEqual([false, false, false, false]);
  });
});

describe("noteLines", () => {
  it("says when the warnings about certificates stop and start", () => {
    const text = (from?: string, to?: string) =>
      noteLines([{ kind: "cert_days_replaced", record: "settings", from, to }], t).changed[0].text;
    expect(text("7, 14")).toBe("This workspace stops warning about expiring certificates.");
    expect(text(undefined, "3")).toBe("This workspace starts to warn about an expiring certificate, 3 days ahead.");
    expect(text("7", "3")).toContain("3 days ahead instead of 7");
  });

  const note = (kind: string, rest: Partial<WorkspaceportChange> = {}): WorkspaceportChange => ({ kind, record: "monitor", ...rest });

  it("tells what is left out from what is changed, and says the same thing once", () => {
    const { leftOut, changed } = noteLines(
      [
        note("kuma_monitor_skipped_type", { name: "Game", reason: "steam" }),
        note("kuma_monitor_skipped_type", { name: "Other game", reason: "steam" }),
        note("kuma_monitor_skipped_type", { name: "Clock", reason: "ntp" }),
        note("kuma_channel_skipped_provider", { record: "notificationChannel", ref: "1", name: "Phone", reason: "line", monitors: ["Site 1", "Site 2"] }),
        note("kuma_channel_skipped_provider", { record: "notificationChannel", ref: "2", name: "Pager", reason: "line", monitors: ["Site 3"] }),
        note("retention_replaced", { record: "settings", name: "dataRetentionDays", from: "365", to: "180" }),
        note("kuma_value_changed", { name: "Fast", reason: "packet_size", from: "5", to: "16" }),
        note("kuma_push_url", { name: "Backup" }),
        note("monitor_paused_over_limit", { name: "API" }),
        note("monitor_skipped_target_not_allowed", { name: "Db", reason: "10.0.0.9" }),
        note("kuma_not_imported", { record: "file", reason: "user", from: "3" }),
      ],
      t
    );
    expect(leftOut.map((line) => [line.text, line.records, line.monitors])).toEqual([
      ["Peekaping has no monitors of type steam.", ["Game", "Other game"], []],
      ["Peekaping has no monitors of type ntp.", ["Clock"], []],
      ["Peekaping has no notification channel for line.", ["Phone"], ["Site 1", "Site 2"]],
      ["Peekaping has no notification channel for line.", ["Pager"], ["Site 3"]],
      ['The monitor "Db" was left out: this install blocks its target 10.0.0.9.', [], []],
      ["Users: 3. Invite people to this workspace instead.", [], []],
    ]);
    expect(changed.map((line) => [line.text, line.records])).toEqual([
      ["This workspace keeps its history for 180 days instead of 365.", []],
      ['The setting "packet size" gets another value.', ["Fast (5 → 16)"]],
      [expect.stringContaining("/api/v1/push/"), ["Backup"]],
      [expect.stringContaining('The monitor "API" comes in paused'), []],
    ]);
  });

  // Every kind the server's kumaimport package has, so that none falls back to the generic line
  it.each([
    ["kuma_monitor_skipped_type", "x"], ["kuma_skipped_invalid", "x"],
    ["kuma_channel_skipped_provider", "x"], ["kuma_channel_skipped_provider", "apprise"], ["kuma_maintenance_skipped", "x"], ["kuma_setting_dropped", "x"],
    ["kuma_setting_dropped", "domain_expiry_notification"], ["kuma_value_changed", "x"], ["kuma_value_changed", "payload"],
    ["kuma_value_changed", "monitor_group"], ["kuma_name_changed", ""], ["kuma_paused_by_group", "x"], ["kuma_push_url", ""], ["retention_replaced", ""], ["cert_days_replaced", ""],
    ["kuma_not_imported", "user"], ["kuma_not_imported", "api_key"], ["kuma_not_imported", "incident"], ["kuma_not_imported", "remote_browser"],
  ])("has a text for %s %s", (kind, reason) => {
    const { leftOut, changed } = noteLines([note(kind, { reason, from: "1", to: "2" })], t);
    const [line] = [...leftOut, ...changed];
    expect(line.text).not.toMatch(/MISSING|The import changed|\{\{/);
  });
});

it("writes a setting of Uptime Kuma as words", () => {
  expect(settingName("packet_size")).toBe("packet size");
  expect(settingName("keepDataPeriodDays")).toBe("keep data period days");
  expect(settingName("headers.Host")).toBe("headers host");
});
