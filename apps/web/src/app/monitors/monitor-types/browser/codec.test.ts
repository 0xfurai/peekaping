import { describe, expect, it } from "vitest";
import type { MonitorMonitorResponseDto } from "@/api";
import { deserialize, serialize } from "./codec";

const saved = (keyword: unknown) =>
  ({
    type: "browser",
    config: JSON.stringify({ url: "https://example.com", accepted_statuscodes: ["2XX"], keyword }),
  }) as MonitorMonitorResponseDto;

describe("browser codec", () => {
  it.each(["ready", " ready ", " ", ""])("keeps the keyword %j through an edit", (keyword) => {
    const body = serialize(deserialize(saved(keyword)));
    expect(JSON.parse(body.config ?? "{}").keyword).toBe(keyword);
  });

  it("reads a keyword that isn't a text as none", () => {
    expect(deserialize(saved(undefined)).keyword).toBe("");
    expect(deserialize(saved(null)).keyword).toBe("");
  });
});
