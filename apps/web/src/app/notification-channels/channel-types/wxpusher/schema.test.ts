import { describe, expect, it } from "vitest";
import { SECRET_PLACEHOLDER } from "../../secrets";
import { wxPusherDefaultValues, wxPusherSchema } from "./schema";

describe("WxPusher personal token", () => {
  it("requires one token or the saved secret placeholder", () => {
    const accepts = (spt: string) => wxPusherSchema.safeParse({ ...wxPusherDefaultValues, spt }).success;
    expect(accepts("SPT_example")).toBe(true);
    expect(accepts(SECRET_PLACEHOLDER)).toBe(true);
    for (const value of ["", "SPT_", "APP_example", "SPT_one,SPT_two", "SPT_one SPT_two"]) {
      expect(accepts(value)).toBe(false);
    }
  });
});
