import { describe, expect, it } from "vitest";
import { AxiosError, AxiosHeaders } from "axios";
import { lockedStatusPage, unlockFailure } from "./status-page-lock";

const answer = (status: number, data: unknown) => {
  const config = { headers: new AxiosHeaders() };
  return new AxiosError("Request failed", "ERR", config, null, { status, statusText: "", headers: {}, config, data });
};

describe("lockedStatusPage", () => {
  it("is the slug of a page that needs its password, and null for any other failure", () => {
    expect(lockedStatusPage(answer(403, { error: { code: "STATUS_PAGE_PASSWORD_REQUIRED", slug: "acme" } }))).toBe("acme");
    expect(lockedStatusPage(answer(403, { message: "Forbidden" }))).toBeNull();
    expect(lockedStatusPage(answer(404, { message: "Status page not found" }))).toBeNull();
    expect(lockedStatusPage(new Error("network"))).toBeNull();
    expect(lockedStatusPage(null)).toBeNull();
  });
});

describe("unlockFailure", () => {
  it("tells a wrong password from a lockout and from a failed request", () => {
    expect(unlockFailure(answer(403, { error: { code: "STATUS_PAGE_PASSWORD_WRONG" } }))).toBe("status.password.wrong");
    expect(unlockFailure(answer(429, { message: "too many attempts" }))).toBe("status.password.too_many_attempts");
    expect(unlockFailure(answer(500, {}))).toBe("status.password.failed");
    expect(unlockFailure(new Error("network"))).toBe("status.password.failed");
  });
});
