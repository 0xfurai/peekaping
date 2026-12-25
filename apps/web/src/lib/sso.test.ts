import { afterEach, describe, expect, it, vi } from "vitest";
import { AxiosError, type AxiosResponse, type InternalAxiosRequestConfig } from "axios";
import { client } from "@/api/client.gen";
import { pathAfterSso, saveSsoFlow, ssoErrorKey, takeSsoFlow } from "./sso";

const memoryStorage = () => {
  const items = new Map<string, string>();
  return {
    getItem: (key: string) => items.get(key) ?? null,
    setItem: (key: string, value: string) => void items.set(key, value),
    removeItem: (key: string) => void items.delete(key),
  } as Storage;
};

const failure = (status: number, data: unknown) =>
  new AxiosError("failed", undefined, undefined, undefined, { status, data } as AxiosResponse);

describe("the SSO flow of a tab", () => {
  it("is given back once", () => {
    const storage = memoryStorage();
    saveSsoFlow({ flow: "f", inviteToken: "pki_1" }, storage);
    expect(takeSsoFlow(storage)).toEqual({ flow: "f", inviteToken: "pki_1" });
    expect(takeSsoFlow(storage)).toBeNull();
  });

  it("is none when what is stored is not one", () => {
    const storage = memoryStorage();
    for (const junk of ["{", "null", '{"flow":1}', "[]"]) {
      storage.setItem("sso-flow", junk);
      expect(takeSsoFlow(storage)).toBeNull();
    }
  });
});

describe("ssoErrorKey", () => {
  it("words a refusal by its code", () => {
    expect(ssoErrorKey(failure(403, { error: { code: "SSO_NO_ACCOUNT" } }))).toBe("auth.sso.errors.no_account");
    expect(ssoErrorKey(failure(400, { error: { code: "SSO_REFUSED" } }))).toBe("auth.sso.errors.expired");
    expect(ssoErrorKey(failure(429, { message: "Too many requests" }))).toBe("auth.errors.rate_limited");
  });

  it("leaves any other failure to the caller", () => {
    expect(ssoErrorKey(failure(403, { error: { code: "LIMIT_REACHED" } }))).toBeUndefined();
    expect(ssoErrorKey(failure(500, null))).toBeUndefined();
    expect(ssoErrorKey(new Error("x"))).toBeUndefined();
  });
});

describe("where a finished sign-in leads", () => {
  const adapter = client.instance.defaults.adapter;
  afterEach(() => {
    client.instance.defaults.adapter = adapter;
  });
  const answer = (valid: boolean) => {
    client.instance.defaults.adapter = async (config) =>
      ({ status: 200, statusText: "OK", headers: {}, config, data: { data: { valid } } }) as AxiosResponse;
  };

  it("is the invite while it can still be accepted, else the start page", async () => {
    answer(true);
    expect(await pathAfterSso("pki_1")).toBe("/invite/pki_1");
    answer(false);
    expect(await pathAfterSso("pki_1")).toBe("/");
    expect(await pathAfterSso()).toBe("/");
  });

  it("is the start page when the invite check never answers", async () => {
    const stalled = vi.fn(
      (config: InternalAxiosRequestConfig) =>
        new Promise<never>((_, reject) => {
          config.signal?.addEventListener?.("abort", () => reject(new AxiosError("canceled", AxiosError.ERR_CANCELED)));
        })
    );
    client.instance.defaults.adapter = stalled;
    expect(await pathAfterSso("pki_1", 20)).toBe("/");
    expect(stalled).toHaveBeenCalledOnce();
  });
});
