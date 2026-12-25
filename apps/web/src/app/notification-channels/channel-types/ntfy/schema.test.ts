import { describe, expect, it } from "vitest";
import { ntfyDefaultValues, ntfySchema } from "./schema";

describe("ntfySchema", () => {
  it("keeps ignore_tls_errors when parsing a saved channel", () => {
    const saved = { ...ntfyDefaultValues, ignore_tls_errors: true };

    expect(ntfySchema.parse(saved).ignore_tls_errors).toBe(true);
  });

  it("defaults ignore_tls_errors to false", () => {
    expect(ntfyDefaultValues.ignore_tls_errors).toBe(false);
  });
});
