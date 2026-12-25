import { describe, expect, it, vi } from "vitest";

describe("the list of time zones", () => {
  it("isn't worked out while the app starts, and only once when it is shown", async () => {
    // supportedValuesOf is not yet in TS types
    const supported = vi.spyOn(Intl as unknown as { supportedValuesOf: () => string[] }, "supportedValuesOf");
    const format = vi.spyOn(Date.prototype, "toLocaleString");
    const { getSortedTimezones } = await import("./timezones");
    expect(supported).not.toHaveBeenCalled();
    expect(format).not.toHaveBeenCalled();

    const timezones = getSortedTimezones();
    // One for the zone and one for UTC
    expect(format).toHaveBeenCalledTimes(timezones.length * 2);

    expect(getSortedTimezones()).toBe(timezones);
    expect(supported).toHaveBeenCalledTimes(1);
    vi.restoreAllMocks();
  });

  it("goes from the furthest behind UTC to the furthest ahead", async () => {
    const { getSortedTimezones, getTimezoneOffsetLabel } = await import("./timezones");
    const timezones = getSortedTimezones();
    const order = ["Pacific/Honolulu", "America/Bogota", "Africa/Abidjan", "Asia/Tokyo", "Pacific/Kiritimati"];
    const positions = order.map((timezone) => timezones.indexOf(timezone));
    expect(positions).not.toContain(-1);
    expect(positions).toEqual([...positions].sort((a, b) => a - b));
    expect(getTimezoneOffsetLabel("Asia/Tokyo")).toBe("UTC+9");
    expect(getTimezoneOffsetLabel("Africa/Abidjan")).toBe("UTC±0");
  });
});
