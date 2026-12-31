import { describe, expect, it } from "vitest";
import type { MonitorMonitorResponseDto } from "@/api";
import { stepSchema } from "./steps";
import { deserialize, serialize } from "./codec";

const saved = (keyword: unknown) =>
  ({
    type: "browser",
    config: JSON.stringify({ url: "https://example.com", accepted_statuscodes: ["2XX"], keyword }),
  }) as MonitorMonitorResponseDto;

describe("browser codec", () => {
  it("keeps the steps through an edit, without what an action doesn't take", () => {
    const steps = [
      { action: "fill", selector: "#user", value: " ann " },
      { action: "click", selector: "text=Sign in" },
      { action: "expect_text", value: "Welcome" },
    ];
    const read = deserialize({
      type: "browser",
      config: JSON.stringify({ url: "https://example.com", accepted_statuscodes: ["2XX"], steps: [...steps, { action: "hover" }] }),
    } as MonitorMonitorResponseDto);
    expect(JSON.parse(serialize(read).config ?? "{}").steps).toEqual(steps);

    read.steps![0] = { action: "click", selector: "#user", value: "left over" };
    expect(JSON.parse(serialize(read).config ?? "{}").steps[0]).toEqual({ action: "click", selector: "#user" });
  });

  it.each([
    [{ action: "click", selector: " ", value: "" }, ["selector"]],
    [{ action: "click", selector: "text=", value: "" }, ["selector"]],
    [{ action: "expect_text", selector: "", value: "" }, ["value"]],
    [{ action: "fill", selector: "#a", value: "" }, null],
    [{ action: "expect_script", selector: "", value: "true" }, null],
    [{ action: "expect_text", selector: "", value: "a".repeat(5001) }, ["value"]],
    [{ action: "expect_text", selector: "", value: "🙂".repeat(5000) }, null],
    [{ action: "click", selector: "#a", value: "a".repeat(5001) }, null],
  ])("checks the fields of the step %j", (step, path) => {
    const result = stepSchema.safeParse(step);
    expect(result.error?.issues[0].path ?? null).toEqual(path);
  });

  it.each(["ready", " ready ", " ", ""])("keeps the keyword %j through an edit", (keyword) => {
    const body = serialize(deserialize(saved(keyword)));
    expect(JSON.parse(body.config ?? "{}").keyword).toBe(keyword);
  });

  it("reads a keyword that isn't a text as none", () => {
    expect(deserialize(saved(undefined)).keyword).toBe("");
    expect(deserialize(saved(null)).keyword).toBe("");
  });
});
