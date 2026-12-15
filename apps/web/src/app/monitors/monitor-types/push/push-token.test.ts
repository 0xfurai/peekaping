import { afterEach, describe, expect, it, vi } from "vitest";
import { generatePushToken } from "./push-token";

afterEach(() => vi.restoreAllMocks());

describe("generatePushToken", () => {
  it("is 24 characters of 0-9 and a-z", () => {
    expect(generatePushToken()).toMatch(/^[0-9a-z]{24}$/);
  });

  it("takes its randomness from crypto.getRandomValues", () => {
    const spy = vi.spyOn(globalThis.crypto, "getRandomValues");
    generatePushToken();
    expect(spy).toHaveBeenCalled();
  });

  it("makes a different token each time", () => {
    expect(generatePushToken()).not.toBe(generatePushToken());
  });

  it("maps bytes to the alphabet and discards bytes of 252 and above (no modulo bias)", () => {
    // 252, 253 and 255 are rejected; 251 and 36 wrap round: 251 % 36 = 35 ("z"), 36 % 36 = 0 ("0").
    const bytes = [0, 1, 9, 10, 35, 36, 251, 252, 253, 255, 37, 71, 72, 100, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23];
    let cursor = 0;
    vi.spyOn(globalThis.crypto, "getRandomValues").mockImplementation(((array: Uint8Array) => {
      for (let i = 0; i < array.length; i++) array[i] = bytes[cursor++ % bytes.length];
      return array;
    }) as never);
    expect(generatePushToken()).toBe("019az0z1z0sbcdefghijklmn");
  });
});
