import { describe, expect, it } from "vitest";
import { AxiosError, AxiosHeaders } from "axios";
import { openSessionErrorKey, opensAgainTooSoon } from "./open-session";

const answer = (status: number) => {
  const config = { headers: new AxiosHeaders() };
  return new AxiosError("Request failed", "ERR", config, null, { status, statusText: "", headers: {}, config, data: {} });
};

describe("opensAgainTooSoon", () => {
  it("lets the first session open", () => {
    expect(opensAgainTooSoon(null, 1_000)).toBe(false);
  });

  it("holds back a session right after the last one, and not later", () => {
    expect(opensAgainTooSoon(1_000, 2_000)).toBe(true);
    expect(opensAgainTooSoon(1_000, 60_000)).toBe(false);
  });
});

describe("openSessionErrorKey", () => {
  it("explains a refused address", () => {
    expect(openSessionErrorKey(answer(403))).toBe("login_off.address_not_allowed");
  });

  it("gives any other failure the general text", () => {
    expect(openSessionErrorKey(answer(500))).toBe("auth.errors.generic");
    expect(openSessionErrorKey(new Error("offline"))).toBe("auth.errors.generic");
  });
});
