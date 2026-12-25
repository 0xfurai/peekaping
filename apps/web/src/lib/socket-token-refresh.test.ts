import { AxiosError } from "axios";
import { describe, expect, it } from "vitest";
import { refreshSocketTokens } from "./socket-token-refresh";

const answeredWith = (status: number) => () =>
  Promise.reject(new AxiosError("failed", "ERR_BAD_RESPONSE", undefined, undefined, { status } as never));

describe("refreshSocketTokens", () => {
  it("returns the new tokens", async () => {
    const request = async (token: string) => ({ accessToken: `access-of-${token}`, refreshToken: "refresh-2" });
    expect(await refreshSocketTokens("refresh-1", request)).toEqual({
      kind: "refreshed",
      accessToken: "access-of-refresh-1",
      refreshToken: "refresh-2",
    });
  });

  it("keeps the refresh token the server sends no new one for", async () => {
    const request = async () => ({ accessToken: "access-2" });
    expect(await refreshSocketTokens("refresh-1", request)).toEqual({
      kind: "refreshed",
      accessToken: "access-2",
      refreshToken: "refresh-1",
    });
  });

  it("is rejected without a refresh token, and asks nothing", async () => {
    let asked = false;
    const request = async () => {
      asked = true;
      return { accessToken: "x" };
    };
    expect(await refreshSocketTokens(null, request)).toEqual({ kind: "rejected" });
    expect(asked).toBe(false);
  });

  it.each([401, 403])("is rejected when the server answers %i", async (status) => {
    expect(await refreshSocketTokens("refresh-1", answeredWith(status))).toEqual({ kind: "rejected" });
  });

  it.each([429, 500, 502, 503])("is only failed when the server answers %i", async (status) => {
    expect(await refreshSocketTokens("refresh-1", answeredWith(status))).toEqual({ kind: "failed" });
  });

  it("is only failed on a network error", async () => {
    const request = () => Promise.reject(new AxiosError("Network Error", "ERR_NETWORK"));
    expect(await refreshSocketTokens("refresh-1", request)).toEqual({ kind: "failed" });
  });

  it("is only failed when the answer has no access token", async () => {
    expect(await refreshSocketTokens("refresh-1", async () => ({}))).toEqual({ kind: "failed" });
  });
});
